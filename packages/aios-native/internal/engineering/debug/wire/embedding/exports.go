package embedding

import (
	"context"
	"fmt"
	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"math"
	"os"
	"path/filepath"
)

func (p *peer) operation(op string, b d.Value) (d.Value, error) {
	switch op {
	case "storage.new":
		return d.S(p.newStorage(b.Get("owner").Text, p.values.decode(b.Get("root")))), nil
	case "storage.call":
		args := []d.Value{}
		for _, g := range b.Get("arguments").Items {
			args = append(args, p.values.decode(g))
		}
		return p.storageCall(b.Get("handle").Text, b.Get("method").Text, args)
	case "bus.new":
		id := p.id("bus")
		p.mu.Lock()
		p.buses[id] = &eventBus{owner: b.Get("owner").Text, sets: map[string][]*listener{}}
		p.mu.Unlock()
		return d.S(id), nil
	case "bus.on":
		p.on(b.Get("handle").Text, p.values.decode(b.Get("event")), listener{kind: "listener", id: b.Get("listener").Text})
		return d.U, nil
	case "bus.off":
		p.off(b.Get("handle").Text, p.values.decode(b.Get("event")), b.Get("listener").Text)
		return d.U, nil
	case "bus.emit.start":
		e := p.startEmission(b.Get("handle").Text, p.values.decode(b.Get("event")), b.Get("reference").Text, d.U)
		return p.nextEmission(e, d.U, nil), nil
	case "bus.emit.next":
		p.mu.Lock()
		e := p.emissions[b.Get("emission").Text]
		p.mu.Unlock()
		if e == nil {
			return d.O(d.F("done", d.B(true))), nil
		}
		v := d.U
		if b.Get("error").Kind == j.Undefined {
			v = p.values.decode(b.Get("value"))
		}
		return p.nextEmission(e, v, callerError(b.Get("error"))), nil
	case "api.new":
		id := p.id("api")
		a := &apiServer{p: p, owner: b.Get("owner").Text, storeOwner: b.Get("storage").Text, bus: b.Get("bus").Text, eventOwner: b.Get("events").Text, sse: api.NewEventBus()}
		p.mu.Lock()
		p.apis[id] = a
		p.mu.Unlock()
		if a.bus != "" {
			p.on(a.bus, d.S("log"), listener{kind: "api", id: id})
		}
		return d.S(id), nil
	case "api.listen", "server.http":
		p.mu.Lock()
		a := p.apis[b.Get("handle").Text]
		p.mu.Unlock()
		if a == nil {
			return d.U, fmt.Errorf("Unknown public API handle")
		}
		v := p.values.decode(b.Get("port"))
		n := d.Number(v)
		var e error
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < 0 || n > 65535 {
			e = fmt.Errorf("options.port should be >= 0 and < 65536. Received type number (%s).", j.NumberString(n))
		} else {
			e = a.listen(int(n))
		}
		if op == "server.http" && e != nil && api.AddressInUse(e) {
			return d.O(d.F("owns", d.B(false)), d.F("port", v), d.F("warning", d.S(app.OccupiedWarning(int(n))))), nil
		}
		if e != nil {
			return d.U, e
		}
		return d.O(d.F("owns", d.B(true)), d.F("port", a.address().Get("port"))), nil
	case "api.address":
		p.mu.Lock()
		a := p.apis[b.Get("handle").Text]
		p.mu.Unlock()
		if a == nil {
			return d.O(d.F("port", d.N(0))), nil
		}
		return a.address(), nil
	case "api.close":
		p.mu.Lock()
		a := p.apis[b.Get("handle").Text]
		p.mu.Unlock()
		if a == nil {
			return d.U, nil
		}
		return d.U, a.close()
	case "api.broadcast":
		p.mu.Lock()
		a := p.apis[b.Get("handle").Text]
		p.mu.Unlock()
		if a != nil && b.Get("error").Kind == j.Undefined {
			value := p.values.decode(b.Get("value"))
			raw := "undefined"
			if value.Kind != j.Undefined {
				raw = value.Text
			}
			a.broadcast(raw)
		}
		return d.U, nil
	case "handler.call", "mcp.call":
		owner := b.Get("owner").Text
		handler := wire.Handler{Invoke: func(method string, args ...d.Value) (d.Value, error) { return p.method(owner, method, args)() }}
		args := p.values.decode(b.Get("arguments"))
		if op == "mcp.call" {
			args = d.Coalesce(args, d.O())
		}
		value, e := handler.Call(context.Background(), b.Get("name").Text, args)
		if op == "handler.call" {
			return value, e
		}
		if e != nil {
			if origin := errorValue(e).Get("reference"); origin.Kind == j.String {
				desc, de := p.callback(d.O(d.F("action", d.S("error-describe")), d.F("reference", origin)))
				if de != nil {
					return d.U, de
				}
				value = d.Error(desc.Text)
			} else {
				value = d.Error(e.Error())
			}
		}
		text, se := p.serialize(value, 0)
		if se != nil {
			return d.U, se
		}
		result := d.O(d.F("content", d.A(d.O(d.F("type", d.S("text")), d.F("text", d.S(string(text)))))))
		if e != nil {
			result.Set("isError", d.B(true))
		}
		return result, nil
	case "mcp.tools":
		return d.O(d.F("tools", p.values.decode(b.Get("definitions")))), nil
	case "server.config":
		options := p.values.decode(b.Get("options"))
		if options.Kind == j.Undefined {
			options = d.O()
		}
		home, e := os.UserHomeDir()
		if e != nil {
			return d.U, e
		}
		return d.O(d.F("port", d.Coalesce(d.Property(options, "port"), d.N(39200))), d.F("dataDir", d.Coalesce(d.Property(options, "dataDir"), d.S(filepath.Join(home, ".debug-hub")))), d.F("serverInfo", app.ServerInfo()), d.F("capabilities", app.Capabilities())), nil
	case "server.ready":
		lines := []d.Value{}
		for _, s := range app.StartupLines(int(b.Get("port").Num), b.Get("owns").Bool) {
			lines = append(lines, d.S(s))
		}
		return d.A(lines...), nil
	}
	return d.U, fmt.Errorf("Unknown Debug embedding operation: %s", op)
}
