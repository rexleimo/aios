package proxy

import (
	"net/http"
	"net/url"
	"testing"
)

func TestWebSocketProxyPriorityBypassAndLowercaseAuthority(t *testing.T) {
	for _, test := range []struct {
		scheme, want string
		values       map[string]string
	}{
		{"http", "http://ws.invalid", map[string]string{"ws": "http://ws.invalid", "socks": "socks5://socks.invalid", "https": "http://https.invalid", "http": "http://http.invalid"}},
		{"https", "http://wss.invalid", map[string]string{"wss": "http://wss.invalid", "socks": "socks5://socks.invalid", "https": "http://https.invalid"}},
		{"https", "socks5://socks.invalid", map[string]string{"socks": "socks5://socks.invalid", "https": "http://https.invalid"}},
		{"https", "socks5h://socks.invalid", map[string]string{"socks": "http://socks.invalid", "https": "http://https.invalid"}},
		{"http", "", map[string]string{"http": "http://proxy.invalid", "no": "host.example.invalid:80"}},
		{"http", "http://https.invalid", map[string]string{"https": "http://https.invalid", "http": "http://http.invalid"}},
		{"http", "", map[string]string{"http": "http://proxy.invalid", "no": ".example.invalid"}},
	} {
		u, _ := url.Parse(test.scheme + "://host.example.invalid/path")
		actual, err := selector(test.values, true)(&http.Request{URL: u})
		got := ""
		if actual != nil {
			got = actual.String()
		}
		if err != nil || got != test.want {
			t.Fatal("websocket proxy priority/bypass differs")
		}
	}
	values := environment([]string{"HTTPS_PROXY=http://upper.invalid", "https_proxy=http://lower.invalid", "HTTP_PROXY=http://upper.invalid", "http_proxy="})
	if values["https"] != "http://lower.invalid" || values["http"] != "" {
		t.Fatal("lowercase proxy authority differs")
	}
	for _, raw := range []string{"http://localhost", "http://a.example.invalid", "http://127.0.0.1", "http://host.invalid:123"} {
		u, _ := url.Parse(raw)
		if !bypass(u, "<local>,.example.invalid,127.0.0.0/8,host.invalid:123") {
			t.Fatal("proxy bypass differs")
		}
	}
}
