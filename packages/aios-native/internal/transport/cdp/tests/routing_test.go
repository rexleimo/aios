package cdp_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

func responder(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, data, err := c.Read(ctx)
	if err != nil {
		return
	}
	var value map[string]any
	_ = json.Unmarshal(data, &value)
	write(ctx, c, map[string]any{"id": value["id"], "result": map[string]any{"ok": true}})
}

func TestDiscoveryAndWebSocketCrossAuthorityRedirects(t *testing.T) {
	ws := httptest.NewServer(http.HandlerFunc(responder))
	defer ws.Close()
	for _, status := range []int{300, 301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "ws"+strings.TrimPrefix(ws.URL, "http")+"/different?token=fixture")
				w.WriteHeader(status)
			}))
			defer gate.Close()
			discovery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": "ws" + strings.TrimPrefix(gate.URL, "http") + "/gateway"})
			}))
			defer discovery.Close()
			for _, httpStatus := range []int{301, 302, 303, 307, 308} {
				start := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Location", discovery.URL+"/announced")
					w.WriteHeader(httpStatus)
				}))
				client, err := cdp.Open(context.Background(), cdp.Config{URL: start.URL, HTTPClient: start.Client()})
				start.Close()
				check(t, err == nil, "cross-authority discovery/WS redirect rejected")
				data, err := client.Command(context.Background(), "", "Control", nil)
				client.Close()
				check(t, err == nil && string(data) == `{"ok":true}`, "redirected command failed")
			}
		})
	}
}

func TestProxyOwnsReservedRemoteDestinationWithoutOutboundDial(t *testing.T) {
	var proxyRequests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyRequests.Add(1)
		if r.URL.Hostname() != "configured.invalid" && r.URL.Hostname() != "announced.invalid" {
			w.WriteHeader(400)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/json/version") {
			if r.URL.Query().Get("kept") != "yes" || r.URL.EscapedPath() != "/base%2Froute/json/version" {
				w.WriteHeader(400)
				return
			}
			fmt.Fprint(w, `{"webSocketDebuggerUrl":"ws://announced.invalid/different?route=preserved"}`)
			return
		}
		responder(w, r)
	}))
	defer proxy.Close()
	u, _ := url.Parse(proxy.URL)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(u)
	defer transport.CloseIdleConnections()
	client, err := cdp.Open(context.Background(), cdp.Config{URL: "http://configured.invalid/base%2Froute?kept=yes", HTTPClient: &http.Client{Transport: transport}})
	check(t, err == nil, "configured remote/proxy authority rejected")
	defer client.Close()
	_, err = client.Command(context.Background(), "", "Control", nil)
	check(t, err == nil && proxyRequests.Load() == 2, "announced remote was rewritten or bypassed proxy")
}

func TestTLSVerificationAndWSSDowngrade(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": "wss" + strings.TrimPrefix(server.URL, "https") + "/socket"})
			return
		}
		responder(w, r)
	}))
	defer server.Close()
	client, err := cdp.Open(context.Background(), cdp.Config{URL: server.URL, HTTPClient: server.Client()})
	check(t, err == nil, "trusted fixture TLS rejected")
	client.Close()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	defer transport.CloseIdleConnections()
	_, err = cdp.Open(context.Background(), cdp.Config{URL: server.URL, HTTPClient: &http.Client{Transport: transport}})
	check(t, err == cdp.ErrCommand, "untrusted TLS accepted")
	plain := httptest.NewServer(http.HandlerFunc(responder))
	defer plain.Close()
	secureRedirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "ws"+strings.TrimPrefix(plain.URL, "http")+"/socket")
		w.WriteHeader(302)
	}))
	defer secureRedirect.Close()
	discovery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": "wss" + strings.TrimPrefix(secureRedirect.URL, "https") + "/route"})
	}))
	defer discovery.Close()
	_, err = cdp.Open(context.Background(), cdp.Config{URL: discovery.URL, HTTPClient: secureRedirect.Client()})
	check(t, err == cdp.ErrCommand, "WSS to WS redirect allowed")
}

func TestHTTPSConnectProxyWithScopedFixtureTrust(t *testing.T) {
	var target *httptest.Server
	target = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/version" {
			fmt.Fprintf(w, `{"webSocketDebuggerUrl":"wss%s/socket"}`, strings.TrimPrefix(target.URL, "https"))
			return
		}
		responder(w, r)
	}))
	defer target.Close()
	var connects atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" {
			w.WriteHeader(400)
			return
		}
		connects.Add(1)
		destination, err := net.Dial("tcp", strings.TrimPrefix(target.URL, "https://"))
		if err != nil {
			w.WriteHeader(502)
			return
		}
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			destination.Close()
			return
		}
		defer connection.Close()
		defer destination.Close()
		_, _ = io.WriteString(connection, "HTTP/1.1 200 Connection Established\r\n\r\n")
		done := make(chan struct{})
		go func() { _, _ = io.Copy(destination, connection); close(done) }()
		_, _ = io.Copy(connection, destination)
		connection.Close()
		<-done
	}))
	defer proxy.Close()
	proxyURL, _ := url.Parse(proxy.URL)
	pool := x509.NewCertPool()
	pool.AddCert(target.Certificate())
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL), TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	client, err := cdp.Open(context.Background(), cdp.Config{URL: target.URL, HTTPClient: &http.Client{Transport: transport}})
	check(t, err == nil, "CONNECT proxy TLS failed")
	defer client.Close()
	_, err = client.Command(context.Background(), "", "Control", nil)
	check(t, err == nil && connects.Load() >= 1, "TLS route bypassed CONNECT")
}

func TestSourceRedirectRepeatAndDistinctDestinationBounds(t *testing.T) {
	ws := httptest.NewServer(http.HandlerFunc(responder))
	defer ws.Close()
	for _, item := range []struct {
		name      string
		redirects int
		distinct  bool
		success   bool
	}{{"four-repeats", 4, false, true}, {"fifth-repeat", 5, false, false}, {"ten-distinct", 10, true, true}, {"eleventh-distinct", 11, true, false}} {
		t.Run(item.name, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := int(count.Add(1))
				if n <= item.redirects {
					location := "/json/version"
					if item.distinct {
						location = fmt.Sprintf("/r/%d", n)
					}
					w.Header().Set("Location", location)
					w.WriteHeader(302)
					return
				}
				fmt.Fprintf(w, `{"webSocketDebuggerUrl":"ws%s/socket"}`, strings.TrimPrefix(ws.URL, "http"))
			}))
			defer server.Close()
			client, err := cdp.Open(context.Background(), cdp.Config{URL: server.URL, HTTPClient: server.Client()})
			check(t, (err == nil) == item.success, "urllib redirect boundary differs")
			if client != nil {
				client.Close()
			}
		})
	}
}
