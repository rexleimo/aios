package storage

import (
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"math"
)

func (s *Store) CreateSession(input d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		s.ensure()
		id := input.Get("sessionId")
		if id.Nullish() {
			id = d.S(s.uuid())
		}
		session := d.Session(input, id, s.epoch())
		s.write(s.named("sessions", id), session, 2)
		return session
	})
}
func (s *Store) GetSession(id d.Value) (d.Value, error) {
	return d.Catch(func() d.Value { return s.get("sessions", id) })
}
func (s *Store) ListSessions() (d.Value, error) {
	return d.Catch(func() d.Value { return s.list("sessions", d.U, true) })
}
func (s *Store) GetSessionDetail(id d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		session := s.Virtual("getSession", id)
		if !session.Truthy() {
			return d.Null
		}
		events := []d.Value{}
		traces := []d.Value{}
		seen := []d.Value{}
		futures := []func() (d.Value, error){}
		for _, e := range s.Virtual("readEvents").Items {
			if !d.Equal(d.Property(e, "sessionId"), id) {
				continue
			}
			events = append(events, e)
			tid := d.Optional(d.Property(e, "trace"), "traceId")
			if !tid.Truthy() {
				continue
			}
			found := false
			for _, x := range seen {
				if d.Equal(x, tid) {
					found = true
					break
				}
			}
			if found {
				continue
			}
			seen = append(seen, tid)
			futures = append(futures, s.Begin("getTrace", tid))
		}
		for _, future := range futures {
			trace, e := future()
			d.Must(e)
			if trace.Truthy() {
				traces = append(traces, trace)
			}
		}
		return d.O(d.F("session", session), d.F("events", d.A(events...)), d.F("traces", d.A(traces...)))
	})
}
func (s *Store) updateTimestamp(id, when d.Value) {
	session := s.Virtual("getSession", id)
	if !session.Truthy() {
		return
	}
	value := d.N(math.Max(d.Number(d.Property(session, "updatedAt")), d.Number(when)))
	if s.setProperty != nil {
		var e error
		session, e = s.setProperty(session, "updatedAt", value)
		d.Must(e)
	} else {
		session.Set("updatedAt", value)
	}
	s.write(s.named("sessions", id), session, 2)
}
