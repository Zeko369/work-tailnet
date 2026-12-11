// Package gateway exposes only named MCP endpoints on loopback. It is not an
// HTTP forward proxy and never uses application-wide proxy environment settings.
package gateway

import (
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

const Prefix = "/mcp-proxy/"

type Handler struct {
	config    string
	address   string
	transport *http.Transport
}

func New(config, upstream, address string) *Handler {
	// Explicit proxy selection prevents recursion if this daemon inherits an old
	// HTTP_PROXY. HTTPS dialing and DNS resolution happen through work Tailscale.
	t := &http.Transport{
		Proxy:               http.ProxyURL(&url.URL{Scheme: "http", Host: upstream}),
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConns:        100, MaxIdleConnsPerHost: 10,
		IdleConnTimeout: 90 * time.Second, ExpectContinueTimeout: time.Second,
	}
	return &Handler{config: config, address: address, transport: t}
}

func (h *Handler) Close() { h.transport.CloseIdleConnections() }

func (h *Handler) localAuthority(authority string) bool {
	host, port, err := net.SplitHostPort(authority)
	_, ownPort, _ := net.SplitHostPort(h.address)
	return err == nil && port == ownPort && (host == "127.0.0.1" || host == "localhost")
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Reject forward-proxy use, DNS-rebinding Host headers, and browser cross-origin
	// requests before forwarding any credentials or contacting the work tailnet.
	if r.Method == http.MethodConnect || r.URL.IsAbs() || !h.localAuthority(r.Host) {
		http.Error(w, "use the local MCP endpoint", http.StatusBadRequest)
		return
	}
	if values := r.Header.Values("Origin"); len(values) != 0 {
		origin, err := url.Parse(values[0])
		if len(values) != 1 || err != nil || origin.Scheme != "http" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" || !h.localAuthority(origin.Host) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
	}
	routes, err := Load(h.config)
	if err != nil {
		http.Error(w, "MCP routing configuration unavailable", http.StatusServiceUnavailable)
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "{\"service\":\"work-tailnet-mcp\",\"status\":\"ok\"}\n")
		return
	}
	name := strings.TrimPrefix(r.URL.Path, Prefix)
	if !strings.HasPrefix(r.URL.Path, Prefix) || !Name.MatchString(name) || routes[name] == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost && r.Method != http.MethodDelete {
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "unsupported MCP method", http.StatusMethodNotAllowed)
		return
	}
	target := routes[name]
	forward := httputil.ReverseProxy{
		Transport:     h.transport,
		FlushInterval: -1,
		Rewrite: func(p *httputil.ProxyRequest) {
			out := *target
			if p.In.URL.RawQuery != "" {
				if out.RawQuery != "" {
					out.RawQuery += "&"
				}
				out.RawQuery += p.In.URL.RawQuery
			}
			p.Out.URL = &out
			p.Out.Host = target.Host
			p.Out.Header.Del("Proxy-Authorization")
			p.Out.Header.Del("Proxy-Connection")
			// The incoming local Origin was validated above. Present the actual
			// upstream origin when a native client explicitly supplied an Origin.
			if p.In.Header.Get("Origin") != "" {
				p.Out.Header.Set("Origin", target.Scheme+"://"+target.Host)
			}
		},
		ModifyResponse: func(r *http.Response) error {
			if r.StatusCode >= 300 && r.StatusCode < 400 && r.Header.Get("Location") != "" {
				return errors.New("configure the final MCP URL; redirects are not followed")
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "MCP upstream unavailable or redirected; check the configured endpoint", http.StatusBadGateway)
		},
		// Transport errors may contain URLs. Never log URLs, headers or payloads.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	forward.ServeHTTP(w, r)
}
