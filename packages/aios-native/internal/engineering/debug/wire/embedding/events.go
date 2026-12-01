package embedding

import (
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type listener struct {
	kind, id string
	active   bool
}
type eventBus struct {
	owner string
	sets  map[string][]*listener
}
type emission struct {
	id, bus, key, reference string
	cursor                  int
	pending                 *listener
	initial                 d.Value
}

func eventKey(v d.Value) string {
	if v.Kind == j.Object || v.Kind == j.Array {
		return "ref:" + v.Text
	}
	return fmt.Sprintf("%d:%s", v.Kind, v.JSString())
}
func (p *peer) on(bus string, event d.Value, l listener) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.buses[bus]
	if b == nil {
		panic(fmt.Errorf("Unknown public EventBus handle"))
	}
	key := eventKey(event)
	for _, old := range b.sets[key] {
		if old.active && old.kind == l.kind && old.id == l.id {
			return
		}
	}
	l.active = true
	b.sets[key] = append(b.sets[key], &l)
}
func (p *peer) off(bus string, event d.Value, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.buses[bus]
	if b == nil {
		return
	}
	for _, l := range b.sets[eventKey(event)] {
		if l.kind == "listener" && l.id == id {
			l.active = false
		}
	}
}
func (p *peer) startEmission(bus string, key d.Value, reference string, initial d.Value) *emission {
	e := &emission{id: p.id("emit"), bus: bus, key: eventKey(key), reference: reference, initial: initial}
	p.mu.Lock()
	p.emissions[e.id] = e
	p.mu.Unlock()
	return e
}
func (p *peer) nextEmission(e *emission, previous d.Value, previousError error) d.Value {
	if e.pending != nil && e.pending.kind == "api" && previousError == nil {
		raw := "undefined"
		if previous.Kind != j.Undefined {
			raw = previous.Text
		}
		p.mu.Lock()
		api := p.apis[e.pending.id]
		p.mu.Unlock()
		if api != nil {
			api.broadcast(raw)
		}
	}
	e.pending = nil
	p.mu.Lock()
	b := p.buses[e.bus]
	var next *listener
	if b != nil {
		set := b.sets[e.key]
		for e.cursor < len(set) {
			l := set[e.cursor]
			e.cursor++
			if l.active {
				copy := *l
				next = &copy
				break
			}
		}
	}
	if next == nil {
		delete(p.emissions, e.id)
		p.mu.Unlock()
		return d.O(d.F("done", d.B(true)))
	}
	owner := b.owner
	p.mu.Unlock()
	e.pending = next
	action := d.O(d.F("emission", d.S(e.id)), d.F("reference", d.S(e.reference)))
	if e.initial.Kind != j.Undefined {
		action.Set("initial", e.initial)
		e.initial = d.U
	}
	if next.kind == "api" {
		action.Set("action", d.S("serialize-reference"))
	} else {
		action.Set("action", d.S("listener"))
		action.Set("owner", d.S(owner))
		action.Set("listener", d.S(next.id))
	}
	return action
}
func (p *peer) emitNative(bus string, value d.Value) {
	g := p.values.encode(value)
	reference := g.Get("id").Text
	if reference == "" {
		reference = p.id("data")
	}
	e := p.startEmission(bus, d.S("log"), reference, g)
	previous := d.U
	var previousError error
	for {
		action := p.nextEmission(e, previous, previousError)
		if action.Get("done").Bool {
			return
		}
		previous, previousError = p.callback(action)
	}
}
