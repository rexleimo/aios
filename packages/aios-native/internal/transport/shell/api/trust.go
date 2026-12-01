package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type TrustOptions struct {
	Token string
	Port  int
}
type TrustRequest struct{ Pathname, Cookie, Origin, SecFetchSite string }
type TrustDecision struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

// DecideTrust preserves the source gate's ordering and its custom-scheme
// origins. No configured token never means an unauthenticated local service.
func DecideTrust(r TrustRequest, options TrustOptions) TrustDecision {
	deny := func(reason string) TrustDecision { return TrustDecision{"deny", reason} }
	if options.Token == "" {
		return deny("no-token-configured")
	}
	if r.SecFetchSite == "cross-site" {
		return deny("cross-site")
	}
	if r.Origin != "" && !selfOrigin(r.Origin, options.Port) {
		return deny("foreign-origin")
	}
	if r.Pathname == "/t/"+options.Token || r.Pathname == "/t/"+options.Token+"/" {
		return TrustDecision{"bootstrap", "token-exchange"}
	}
	if r.Cookie == options.Token {
		return TrustDecision{"allow", "cookie"}
	}
	return deny("missing-token")
}
func selfOrigin(origin string, port int) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	host := u.Hostname()
	if u.Scheme == "http" || u.Scheme == "https" {
		host = strings.ToLower(host)
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return false
	}
	originPort := 0
	if explicit := u.Port(); explicit != "" {
		var err error
		originPort, err = strconv.Atoi(explicit)
		if err != nil || originPort < 0 || originPort > 65535 {
			return false
		}
	} else if u.Scheme == "https" {
		originPort = 443
	} else if u.Scheme == "http" {
		originPort = 80
	}
	return originPort == port
}

// TrustGate wraps every route, including assets and token exchange. The route
// owner remains the existing Console API; this wrapper owns only HTTP trust.
func TrustGate(next http.Handler, options TrustOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie := ""
		if c, err := r.Cookie("aios_ui_token"); err == nil {
			cookie = c.Value
		}
		decision := DecideTrust(TrustRequest{r.URL.Path, cookie, r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")}, options)
		switch decision.Action {
		case "deny":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("X-Aios-Deny", decision.Reason)
			w.WriteHeader(403)
			_, _ = fmt.Fprintf(w, "forbidden: %s\n", decision.Reason)
		case "bootstrap":
			target := *r.URL
			target.Path = "/"
			target.RawPath = ""
			target.RawQuery = ""
			target.ForceQuery = false
			target.Fragment = ""
			if target.Host == "" {
				target.Host = r.Host
			}
			if target.Scheme == "" {
				target.Scheme = "http"
				if r.TLS != nil {
					target.Scheme = "https"
				}
			}
			http.SetCookie(w, &http.Cookie{Name: "aios_ui_token", Value: options.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			w.Header().Set("Location", target.String())
			w.WriteHeader(307)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// ComposeTrusted exposes the same concrete applications behind the trust gate.
func ComposeTrusted(c Config, options TrustOptions) (http.Handler, error) {
	owner, err := Compose(c)
	if err != nil {
		return nil, err
	}
	return TrustGate(owner, options), nil
}
