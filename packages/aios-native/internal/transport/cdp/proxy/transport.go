package proxy

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

type proxyURLKey struct{}

type transport struct {
	selectProxy func(*http.Request) (*url.URL, error)
	mu          sync.Mutex
	base        *http.Transport
	socks       map[string]*http.Transport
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
	if u != nil && strings.HasPrefix(u.Scheme, "socks") {
		return t.socksTransport(u).RoundTrip(req)
	}
	connection := t.baseTransport()
	forwarded := req.WithContext(context.WithValue(req.Context(), proxyURLKey{}, u))
	return connection.RoundTrip(forwarded)
}

func (t *transport) baseTransport() *http.Transport {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.base == nil {
		connection := http.DefaultTransport.(*http.Transport).Clone()
		connection.Proxy = func(r *http.Request) (*url.URL, error) {
			u, _ := r.Context().Value(proxyURLKey{}).(*url.URL)
			return u, nil
		}
		t.base = connection
	}
	return t.base
}

func (t *transport) socksTransport(u *url.URL) *http.Transport {
	key := u.String()
	t.mu.Lock()
	defer t.mu.Unlock()
	if connection, ok := t.socks[key]; ok {
		return connection
	}
	connection := http.DefaultTransport.(*http.Transport).Clone()
	connection.Proxy = nil
	connection.DialContext = socksDialer(u)
	if t.socks == nil {
		t.socks = map[string]*http.Transport{}
	}
	t.socks[key] = connection
	return connection
}

func (t *transport) close() {
	t.mu.Lock()
	base := t.base
	t.base = nil
	socks := t.socks
	t.socks = nil
	t.mu.Unlock()

	if base != nil {
		base.CloseIdleConnections()
	}
	for _, connection := range socks {
		connection.CloseIdleConnections()
	}
}
