// Package http owns raw RequestURI routing and debug ingest presentation.
package http

import (
	"context"
	"encoding/json"
	"fmt"
	value "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type PublicStore interface {
	WriteLog(d.Value) (d.Value, error)
	ListTraces(d.Value) (d.Value, error)
	GetTrace(d.Value) (d.Value, error)
	SearchLogs(d.Value) (d.Value, error)
	GetStats() (d.Value, error)
	GetHealth() (d.Value, error)
	ClearLogs(d.Value) (d.Value, error)
}
type PublicEvents interface {
	Emit(d.Value)
	Serve(context.Context, http.ResponseWriter)
}
type Handler struct {
	Store   PublicStore
	Events  PublicEvents
	Asset   func() ([]byte, error)
	Encode  func(d.Value, int) ([]byte, error)
	Current func(d.Value) d.Value
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	send := func(status int, v d.Value) {
		encode := h.Encode
		if encode == nil {
			encode = j.Stringify
		}
		b, e := encode(v, 0)
		if e != nil {
			status = 500
			b, _ = j.Stringify(d.Error(e.Error()), 0)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(b)
	}
	uri := r.RequestURI
	if uri == "" {
		uri = "/"
	}
	method := r.Method
	s := h.Store
	if method == "GET" && uri == "/api/events" {
		h.Events.Serve(r.Context(), w)
		return
	}
	status := 200
	result, e := d.Catch(func() d.Value {
		switch {
		case method == "POST" && (uri == "/api/logs/single" || uri == "/api/logs"):
			b, e := io.ReadAll(r.Body)
			d.Must(e)
			b = []byte(text16.DecodeUTF8(b))
			body, e := j.Parse(b)
			if e != nil {
				var invalid any
				parseErr := json.Unmarshal(b, &invalid)
				panic(fmt.Errorf("%s", value.JSONError(b, parseErr)))
			}
			if uri == "/api/logs/single" {
				if !d.ValidLog(body) {
					status = 400
					return d.Error("Invalid log entry: missing or invalid id/timestamp/level/message")
				}
				_, e := s.WriteLog(body)
				d.Must(e)
				if h.Current != nil {
					body = h.Current(body)
				}
				h.Events.Emit(body)
				return d.O(d.F("success", d.B(true)))
			}
			if body.Kind != j.Array {
				status = 400
				return d.Error("Invalid request: expected an array of log entries")
			}
			written := 0
			for _, entry := range body.Items {
				if !d.ValidLog(entry) {
					continue
				}
				_, e := s.WriteLog(entry)
				d.Must(e)
				if h.Current != nil {
					entry = h.Current(entry)
				}
				h.Events.Emit(entry)
				written++
			}
			return d.O(d.F("success", d.B(true)), d.F("count", d.N(float64(written))), d.F("skipped", d.N(float64(len(body.Items)-written))))
		case method == "GET" && uri == "/api/traces":
			v, e := s.ListTraces(d.U)
			d.Must(e)
			return v
		case method == "GET" && strings.HasPrefix(uri, "/api/traces/") && !strings.Contains(uri[len("/api/traces/"):], "/") && len(uri) > len("/api/traces/"):
			v, e := s.GetTrace(d.S(uri[len("/api/traces/"):]))
			d.Must(e)
			if !v.Truthy() {
				status = 404
				return d.Error("Trace not found")
			}
			return v
		case method == "GET" && strings.HasPrefix(uri, "/api/logs/search"):
			q := query(uri)
			q.Set("level", d.Level(q.Get("level")))
			for _, k := range []string{"since", "limit"} {
				v := q.Get(k)
				if v.Truthy() {
					q.Set(k, d.N(v.JSNumber()))
				} else {
					q.Set(k, d.U)
				}
			}
			v, e := s.SearchLogs(q)
			d.Must(e)
			return v
		case method == "GET" && uri == "/api/stats":
			v, e := s.GetStats()
			d.Must(e)
			return v
		case method == "GET" && uri == "/api/health":
			v, e := s.GetHealth()
			d.Must(e)
			return v
		case method == "DELETE" && uri == "/api/logs":
			_, e := s.ClearLogs(d.U)
			d.Must(e)
			return d.O(d.F("success", d.B(true)))
		case method == "GET" && (uri == "/" || uri == "/index.html"):
			return d.U
		default:
			status = 404
			return d.Error("Not found")
		}
	})
	if e != nil {
		send(500, d.Error(e.Error()))
		return
	}
	if result.Kind == j.Undefined {
		b, e := h.Asset()
		if e != nil {
			send(500, d.Error(e.Error()))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(200)
		_, _ = w.Write(b)
		return
	}
	send(status, result)
}
func query(uri string) d.Value {
	q := d.O()
	i := strings.IndexByte(uri, '?')
	if i < 1 {
		return q
	}
	for _, pair := range strings.Split(uri[i+1:], "&") {
		if pair == "" {
			continue
		}
		key, val, ok := strings.Cut(pair, "=")
		if !ok {
			val = ""
		}
		q.Set(forgiving(key), d.S(forgiving(val)))
	}
	return q
}
func forgiving(s string) string {
	// URLSearchParams decodes valid percent bytes, preserving invalid escape text.
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '+' {
			b.WriteByte(' ')
		} else if s[i] == '%' && i+2 < len(s) {
			v, e := url.QueryUnescape(s[i : i+3])
			if e == nil {
				b.WriteString(v)
				i += 2
			} else {
				b.WriteByte(s[i])
			}
		} else {
			b.WriteByte(s[i])
		}
	}
	return text16.DecodeUTF8([]byte(b.String()))
}
