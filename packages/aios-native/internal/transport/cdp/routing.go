package cdp

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp/proxy"
)

func httpClient(injected *http.Client, ws bool) (*http.Client, func()) {
	var client http.Client
	closeIdle := func() {}
	if injected != nil {
		client = *injected
	} else {
		client.Transport, closeIdle = proxy.Transport(ws)
	}
	previous := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if ws {
			if len(via) >= 10 {
				return errors.New("CDP redirect limit")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" || len(via) != 0 && via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme == "http" {
				return errors.New("CDP redirect scheme")
			}
		} else {
			// urllib counts redirect destinations, excluding the original request:
			// four visits per destination and ten distinct destinations are allowed.
			visited := map[string]int{}
			for _, prior := range via[1:] {
				visited[prior.URL.String()]++
			}
			if visited[req.URL.String()] >= 4 || len(visited) >= 10 {
				return errors.New("CDP redirect repeat limit")
			}
		}
		if previous != nil {
			return previous(req, via)
		}
		return nil
	}
	if ws {
		base := client.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		client.Transport = handshakeRedirects{base: base}
	}
	return &client, closeIdle
}

type handshakeRedirects struct{ base http.RoundTripper }

// net/http does not redirect status300. websockets16 does. Rewrite only the
// handshake redirect classification; preserve Location and its WS scheme.
func (t handshakeRedirects) RoundTrip(req *http.Request) (*http.Response, error) {
	response, err := t.base.RoundTrip(req)
	if err != nil {
		return response, err
	}
	status := response.StatusCode
	if status == 300 || status == 301 || status == 302 || status == 303 || status == 307 || status == 308 {
		location := response.Header.Get("Location")
		if parsed, parseErr := url.Parse(location); parseErr == nil {
			if parsed.Scheme == "ws" || parsed.Scheme == "wss" {
				parsed.Scheme = strings.Replace(parsed.Scheme, "ws", "http", 1)
				response.Header.Set("Location", parsed.String())
			}
		}
		if status == 300 {
			response.StatusCode = http.StatusFound
		}
	}
	return response, nil
}
