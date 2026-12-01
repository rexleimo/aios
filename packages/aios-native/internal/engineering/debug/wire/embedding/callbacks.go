package embedding

import (
	"errors"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"strconv"
)

type callbackResult struct {
	value d.Value
	err   error
}

func (p *peer) beginCallback(action d.Value) func() (d.Value, error) {
	p.mu.Lock()
	if p.closing {
		p.mu.Unlock()
		return func() (d.Value, error) { return d.U, errors.New("Native Debug owner closed") }
	}
	p.sequence++
	id := strconv.FormatUint(p.sequence, 10)
	ch := make(chan callbackResult, 1)
	p.callbacks[id] = ch
	p.mu.Unlock()
	action.Set("type", d.S("callback"))
	action.Set("id", d.S(id))
	if e := p.sendControl(action); e != nil {
		p.mu.Lock()
		delete(p.callbacks, id)
		p.mu.Unlock()
		ch <- callbackResult{err: e}
	}
	return func() (d.Value, error) { r := <-ch; return r.value, r.err }
}
func (p *peer) callback(action d.Value) (d.Value, error) { return p.beginCallback(action)() }
func (p *peer) finishCallback(message d.Value) {
	p.mu.Lock()
	ch := p.callbacks[message.Get("id").JSString()]
	delete(p.callbacks, message.Get("id").JSString())
	p.mu.Unlock()
	if ch == nil {
		return
	}
	// Decode mutation snapshots before releasing the waiting native operation.
	for _, g := range message.Get("arguments").Items {
		p.values.decode(g)
	}
	err := callerError(message.Get("error"))
	value := d.U
	if err == nil {
		value = p.values.decode(message.Get("value"))
	}
	ch <- callbackResult{value, err}
}
func (p *peer) serialize(value d.Value, indent int) ([]byte, error) {
	v, e := p.callback(d.O(d.F("action", d.S("serialize")), d.F("value", p.values.encode(value)), d.F("indent", d.N(float64(indent)))))
	if e != nil {
		return nil, e
	}
	if v.Kind == d.U.Kind {
		return []byte("undefined"), nil
	}
	return []byte(v.Text), nil
}
func (p *peer) method(owner, method string, args []d.Value) func() (d.Value, error) {
	a := []d.Value{}
	for _, v := range args {
		a = append(a, p.values.encode(v))
	}
	return p.beginCallback(d.O(d.F("action", d.S("method")), d.F("owner", d.S(owner)), d.F("method", d.S(method)), d.F("arguments", d.A(a...))))
}
func (p *peer) sendControl(v d.Value) error {
	p.mu.Lock()
	c := p.control
	p.mu.Unlock()
	if c == nil {
		return errors.New("Native Debug embedding callback channel is not connected")
	}
	return p.send(c, v)
}
