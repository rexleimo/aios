package proxy

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
)

type transport struct {
	selectProxy func(*http.Request) (*url.URL, error)
	mu          sync.Mutex
	owned       []*http.Transport
}

// Transport keeps the normal HTTP/HTTPS proxy implementation and explicitly
// preserves SOCKS DNS semantics that net/http's built-in SOCKS5 path conflates.
func Transport(websocket bool) (http.RoundTripper, func()) {
	t := &transport{selectProxy: Resolve(websocket)}
	return t, t.close
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	u, err := t.selectProxy(req)
	if err != nil {
		return nil, err
	}
	connection := http.DefaultTransport.(*http.Transport).Clone()
	connection.Proxy = http.ProxyURL(u)
	if u != nil && strings.HasPrefix(u.Scheme, "socks") {
		connection.Proxy = nil
		connection.DialContext = socksDialer(u)
	}
	t.mu.Lock()
	t.owned = append(t.owned, connection)
	t.mu.Unlock()
	return connection.RoundTrip(req)
}

func (t *transport) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, connection := range t.owned {
		connection.CloseIdleConnections()
	}
	t.owned = nil
}
