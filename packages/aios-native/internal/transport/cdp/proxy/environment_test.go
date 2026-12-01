package proxy

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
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

func TestTransportReusesSingleTransportAcrossRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	defer server.Close()

	tr := &transport{selectProxy: func(*http.Request) (*url.URL, error) { return nil, nil }}
	defer tr.close()
	client := &http.Client{Transport: tr}

	var first *http.Transport
	for i := 0; i < 6; i++ {
		resp, err := client.Get(server.URL)
		if err != nil {
			t.Fatalf("request %d failed: %v", i, err)
		}
		_, _ = io.ReadAll(resp.Body)
		resp.Body.Close()

		tr.mu.Lock()
		current := tr.base
		socksCount := len(tr.socks)
		tr.mu.Unlock()
		if current == nil {
			t.Fatal("expected base transport to be initialized")
		}
		if socksCount != 0 {
			t.Fatalf("expected 0 socks transports, got %d", socksCount)
		}
		if first == nil {
			first = current
		} else if current != first {
			t.Fatalf("request %d allocated a new http.Transport instead of reusing", i)
		}
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(server.URL)
			if err != nil {
				errs <- err
				return
			}
			_, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent request failed: %v", err)
	}

	tr.mu.Lock()
	afterConcurrent := tr.base
	tr.mu.Unlock()
	if afterConcurrent != first {
		t.Fatal("concurrent requests replaced the reused http.Transport")
	}

	socksURL, _ := url.Parse("socks5h://127.0.0.1:1080")
	s1 := tr.socksTransport(socksURL)
	s2 := tr.socksTransport(socksURL)
	if s1 == nil || s1 != s2 {
		t.Fatal("expected SOCKS proxy URL to reuse one http.Transport")
	}

	tr.close()
	tr.mu.Lock()
	closedBase, closedSocks := tr.base, len(tr.socks)
	tr.mu.Unlock()
	if closedBase != nil || closedSocks != 0 {
		t.Fatalf("close did not release transports: base=%v socks=%d", closedBase, closedSocks)
	}
}
