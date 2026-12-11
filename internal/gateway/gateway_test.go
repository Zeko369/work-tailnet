package gateway

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func writeConfig(t *testing.T, path string, routes map[string]string) {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"mcpRoutes": routes})
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	server   *httptest.Server
	upstream *httptest.Server
	handler  *Handler
	config   string
	calls    atomic.Int32
}

func setup(t *testing.T, originHandler http.HandlerFunc) *fixture {
	t.Helper()
	f := &fixture{config: filepath.Join(t.TempDir(), "private.json")}
	writeConfig(t, f.config, map[string]string{"one": "https://example.com/mcp?brand=one", "two": "https://example.com/other-mcp"})
	origin := httptest.NewTLSServer(originHandler)
	t.Cleanup(origin.Close)
	f.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.Method != "CONNECT" {
			t.Error("expected HTTPS CONNECT")
			http.Error(w, "bad method", 400)
			return
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Proxy-Authorization") != "" {
			t.Error("credentials leaked outside TLS")
		}
		dest, err := net.Dial("tcp", origin.Listener.Addr().String())
		if err != nil {
			t.Error(err)
			return
		}
		defer dest.Close()
		conn, reader, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		fmt.Fprint(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		go io.Copy(dest, reader)
		io.Copy(conn, dest)
	}))
	t.Cleanup(f.upstream.Close)
	f.server = httptest.NewUnstartedServer(nil)
	f.handler = New(f.config, f.upstream.Listener.Addr().String(), f.server.Listener.Addr().String())
	// Trust the fixture cert, while keeping normal hostname verification enabled.
	f.handler.transport.TLSClientConfig = origin.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	f.server.Config.Handler = f.handler
	f.server.Start()
	t.Cleanup(func() { f.handler.Close(); f.server.Close() })
	return f
}

func request(t *testing.T, f *fixture, method, path, body string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, f.server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 3 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestMCPMethodsAuthSessionsAndAliases(t *testing.T) {
	var seen atomic.Int32
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		if r.TLS == nil || r.Host != "example.com" {
			t.Error("upstream TLS/Host not preserved")
		}
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("origin credentials lost")
		}
		if r.Header.Get("Proxy-Authorization") != "" {
			t.Error("proxy credentials leaked")
		}
		if r.Header.Get("Mcp-Session-Id") != "client-session" || r.Header.Get("Mcp-Protocol-Version") != "2025-06-18" {
			t.Error("MCP headers lost")
		}
		if r.Header.Get("Origin") != "https://example.com" {
			t.Error("origin not rewritten")
		}
		w.Header().Set("Mcp-Session-Id", "server-session")
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "%s %s %s", r.Method, r.URL.RequestURI(), body)
	})
	headers := map[string]string{"Authorization": "Bearer fixture", "Proxy-Authorization": "Basic local-only", "Mcp-Session-Id": "client-session", "Mcp-Protocol-Version": "2025-06-18", "Origin": f.server.URL}
	for _, method := range []string{"POST", "GET", "DELETE"} {
		res := request(t, f, method, "/mcp-proxy/one?cursor=next", `{"jsonrpc":"2.0","id":1}`, headers)
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || res.Header.Get("Mcp-Session-Id") != "server-session" || string(body) != method+` /mcp?brand=one&cursor=next {"jsonrpc":"2.0","id":1}` {
			t.Fatalf("bad response: %d %s", res.StatusCode, body)
		}
	}
	res := request(t, f, "POST", "/mcp-proxy/two", "second", headers)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "POST /other-mcp second" || seen.Load() != 4 {
		t.Fatalf("alias routing: %s", body)
	}
}

func TestStreamingResumeAndCancellation(t *testing.T) {
	cancelled := make(chan struct{})
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Last-Event-ID") != "event-before" {
			t.Error("resume header lost")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "id: event-next\ndata: first\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(cancelled)
	})
	res := request(t, f, "GET", "/mcp-proxy/one", "", map[string]string{"Last-Event-ID": "event-before", "Accept": "text/event-stream"})
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	if err != nil || line != "id: event-next\n" {
		t.Fatalf("stream buffered: %q %v", line, err)
	}
	res.Body.Close()
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream was not cancelled")
	}
}

func TestAllowlistOriginHostAndNotAForwardProxy(t *testing.T) {
	f := setup(t, func(w http.ResponseWriter, _ *http.Request) { t.Error("unexpected upstream request") })
	for _, path := range []string{"/mcp-proxy/missing", "/mcp-proxy/https://example.com/mcp", "/mcp-proxy/one/other", "/anything"} {
		res := request(t, f, "POST", path, "", nil)
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Errorf("%s status=%d", path, res.StatusCode)
		}
	}
	for _, origin := range []string{"https://evil.example", "null", "http://127.0.0.1:1", f.server.URL + "/path"} {
		res := request(t, f, "POST", "/mcp-proxy/one", "", map[string]string{"Origin": origin})
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("origin accepted: %s", origin)
		}
	}
	for _, method := range []string{"PUT", "PATCH", "OPTIONS"} {
		res := request(t, f, method, "/mcp-proxy/one", "", nil)
		res.Body.Close()
		if res.StatusCode != 405 {
			t.Errorf("method %s accepted", method)
		}
	}
	for _, raw := range []string{
		"POST /mcp-proxy/one HTTP/1.1\r\nHost: evil.example\r\nContent-Length: 0\r\n\r\n",
		"CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n",
		"GET https://example.com/mcp HTTP/1.1\r\nHost: example.com\r\n\r\n",
	} {
		conn, _ := net.Dial("tcp", f.server.Listener.Addr().String())
		conn.SetDeadline(time.Now().Add(time.Second))
		fmt.Fprint(conn, raw)
		res, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil || res.StatusCode != 400 {
			t.Errorf("bad proxy request accepted: %v %v", res, err)
		}
		conn.Close()
	}
	if f.calls.Load() != 0 {
		t.Fatal("rejected traffic reached work proxy")
	}
}

func TestReloadAndInvalidConfiguration(t *testing.T) {
	f := setup(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.URL.Path) })
	writeConfig(t, f.config, map[string]string{"new": "https://example.com/new"})
	res := request(t, f, "POST", "/mcp-proxy/one", "", nil)
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatal("removed route still works")
	}
	res = request(t, f, "POST", "/mcp-proxy/new", "", nil)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "/new" {
		t.Fatalf("new route failed: %q", body)
	}
	os.WriteFile(f.config, []byte(`{"mcpRoutes":`), 0600)
	res = request(t, f, "POST", "/mcp-proxy/new", "", nil)
	res.Body.Close()
	if res.StatusCode != 503 {
		t.Fatal("bad config did not fail closed")
	}
}

func TestTLSVerificationRedirectsAndNoFallback(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			w.Header().Set("Location", "https://other.example/mcp")
			w.WriteHeader(307)
			return
		}
		fmt.Fprint(w, "ok")
	})
	res := request(t, f, "POST", "/mcp-proxy/one", "", nil)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal("inherited proxy affected gateway")
	}
	writeConfig(t, f.config, map[string]string{"one": "https://example.com/redirect"})
	res = request(t, f, "POST", "/mcp-proxy/one", "", nil)
	res.Body.Close()
	if res.StatusCode != 502 || res.Header.Get("Location") != "" {
		t.Fatal("redirect escaped gateway")
	}
	writeConfig(t, f.config, map[string]string{"one": "https://wrong.invalid/mcp"})
	res = request(t, f, "POST", "/mcp-proxy/one", "", nil)
	res.Body.Close()
	if res.StatusCode != 502 {
		t.Fatal("invalid TLS certificate accepted")
	}
	f.handler.Close()
	f.upstream.Close()
	writeConfig(t, f.config, map[string]string{"one": "https://example.com/mcp"})
	res = request(t, f, "POST", "/mcp-proxy/one", "", nil)
	res.Body.Close()
	if res.StatusCode != 502 {
		t.Fatal("failed upstream did not fail closed")
	}
}

func TestConfigValidation(t *testing.T) {
	for _, target := range []string{"http://example.com/mcp", "https://user:pass@example.com/mcp", "https://localhost/mcp", "https://127.0.0.1/mcp", "https://[::1]/mcp", "https://example.com/mcp#fragment", "https://example.com:99999/mcp"} {
		if _, err := Target(target); err == nil {
			t.Errorf("accepted %s", target)
		}
	}
	path := filepath.Join(t.TempDir(), "config.json")
	for _, raw := range []string{`null`, `[]`, `{"mcpRoutes":null}`, `{"mcpRoutes":{"bad/name":"https://example.com/mcp"}}`, `{"mcpRoutes":{"one":null}}`} {
		os.WriteFile(path, []byte(raw), 0600)
		if _, err := Load(path); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	os.WriteFile(path, []byte(`{"proxyHosts":["work.example"],"mcpRoutes":{}}`), 0600)
	if routes, err := Load(path); err != nil || len(routes) != 0 {
		t.Fatal("empty route config should be valid", err)
	}
	// A local URL is only an alias: parsing a query cannot change its destination.
	u, _ := url.Parse("http://127.0.0.1:54239/mcp-proxy/one?url=https://other.example")
	if u.Path != "/mcp-proxy/one" {
		t.Fatal("unexpected local URL")
	}
}
