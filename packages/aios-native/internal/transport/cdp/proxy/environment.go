// Package proxy preserves urllib/websockets proxy selection without leaking
// routing configuration to Auth or exposing a production override flag.
package proxy

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
)

// Resolve captures normal connector routing. Explicit HTTPClient construction
// can supply fixture routing without inspecting or changing the real settings.
func Resolve(websocket bool) func(*http.Request) (*url.URL, error) {
	values := environment(os.Environ())
	if len(values) == 0 {
		values = system()
	}
	return selector(values, websocket)
}

func environment(env []string) map[string]string {
	result := map[string]string{}
	cgi := false
	for _, item := range env {
		key, value, ok := strings.Cut(item, "=")
		if key == "REQUEST_METHOD" && value != "" {
			cgi = true
		}
		key = strings.ToLower(key)
		if ok && strings.HasSuffix(key, "_proxy") && value != "" {
			result[strings.TrimSuffix(key, "_proxy")] = value
		}
	}
	// CGI treats uppercase HTTP_PROXY as untrusted request metadata. Lowercase
	// variables have urllib's final authority, including an explicit empty value.
	if cgi {
		delete(result, "http")
	}
	for _, item := range env {
		key, value, ok := strings.Cut(item, "=")
		if ok && key == strings.ToLower(key) && strings.HasSuffix(key, "_proxy") {
			key = strings.TrimSuffix(key, "_proxy")
			delete(result, key)
			if value != "" {
				result[key] = value
			}
		}
	}
	return result
}

func selector(values map[string]string, websocket bool) func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		bypassURL := *req.URL
		if websocket && bypassURL.Port() == "" {
			port := "80"
			if bypassURL.Scheme == "https" || bypassURL.Scheme == "wss" {
				port = "443"
			}
			bypassURL.Host = net.JoinHostPort(bypassURL.Hostname(), port)
		}
		if bypass(&bypassURL, values["no"]) {
			return nil, nil
		}
		keys := []string{req.URL.Scheme}
		if websocket {
			keys = []string{"ws", "socks", "https", "http"}
			if req.URL.Scheme == "https" || req.URL.Scheme == "wss" {
				keys = []string{"wss", "socks", "https"}
			}
		}
		for _, key := range keys {
			if value := values[key]; value != "" {
				if !strings.Contains(value, "://") {
					value = "http://" + value
				}
				if websocket && key == "socks" && strings.HasPrefix(value, "http://") {
					value = "socks5h://" + strings.TrimPrefix(value, "http://")
				}
				return url.Parse(value)
			}
		}
		return nil, nil
	}
}

func bypass(u *url.URL, rules string) bool {
	host, full := strings.ToLower(u.Hostname()), strings.ToLower(u.Host)
	for _, rule := range strings.FieldsFunc(strings.ToLower(rules), func(r rune) bool { return r == ',' || r == ';' }) {
		rule = strings.TrimSpace(rule)
		if rule == "*" || rule == "<local>" && !strings.Contains(host, ".") {
			return true
		}
		if _, network, err := net.ParseCIDR(rule); err == nil && network.Contains(net.ParseIP(host)) {
			return true
		}
		if strings.ContainsAny(rule, "*?") {
			matchHost, _ := path.Match(rule, host)
			matchFull, _ := path.Match(rule, full)
			if matchHost || matchFull {
				return true
			}
		}
		rule = strings.TrimPrefix(strings.TrimPrefix(rule, "*"), ".")
		if rule != "" && (host == rule || full == rule || strings.HasSuffix(host, "."+rule) || strings.HasSuffix(full, "."+rule)) {
			return true
		}
	}
	return false
}
