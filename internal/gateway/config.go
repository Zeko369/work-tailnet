package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var Name = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func Target(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("MCP targets must be HTTPS URLs without credentials or fragments")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("MCP target port must be between 1 and 65535")
		}
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip := net.ParseIP(host); host == "localhost" || strings.HasSuffix(host, ".localhost") || (ip != nil && ip.IsLoopback()) {
		return nil, errors.New("MCP targets must not point to loopback")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

// Load validates every route; invalid edits fail closed for all new requests.
// Other fields belong to the existing PAC/Tailscale configuration and are ignored.
func Load(path string) (map[string]*url.URL, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot read private configuration")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return nil, errors.New("cannot read configuration (maximum 1 MiB)")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields == nil {
		return nil, errors.New("configuration must be a JSON object")
	}
	values := map[string]string{}
	if raw, exists := fields["mcpRoutes"]; exists {
		if string(raw) == "null" || json.Unmarshal(raw, &values) != nil {
			return nil, errors.New("mcpRoutes must map names to HTTPS URLs")
		}
	}
	routes := make(map[string]*url.URL)
	for name, raw := range values {
		if !Name.MatchString(name) {
			return nil, errors.New("MCP route names must use 1-64 lowercase letters, digits, hyphens or underscores")
		}
		target, err := Target(raw)
		if err != nil {
			return nil, err
		}
		routes[name] = target
	}
	return routes, nil
}
