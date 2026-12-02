package storage

import (
	"math"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
)

func (s *Store) CreateSession(input d.Value) (d.Value, error) {
	if err := s.ensure(); err != nil {
		return d.U, err
	}
	id := input.Get("sessionId")
	if id.Nullish() {
		id = d.S(s.uuid())
	}
	p, err := s.named("sessions", id)
	if err != nil {
		return d.U, err
	}
	session := d.Session(input, id, s.epoch())
	if err := s.writeJSON(p, session, 2); err != nil {
		return d.U, err
	}
	return session, nil
}

func (s *Store) GetSession(id d.Value) (d.Value, error) {
	return s.get("sessions", id)
}

func (s *Store) ListSessions() (d.Value, error) {
	return s.list("sessions", d.U, true)
}

func (s *Store) GetSessionDetail(id d.Value) (d.Value, error) {
	session, err := s.GetSession(id)
	if err != nil {
		return d.U, err
	}
	if !session.Truthy() {
		return d.Null, nil
	}
	allEvents, err := s.ReadEvents(d.U)
	if err != nil {
		return d.U, err
	}
	events := []d.Value{}
	traces := []d.Value{}
	seen := map[string]bool{}
	for _, ev := range allEvents.Items {
		if !d.Equal(ev.Get("sessionId"), id) {
			continue
		}
		events = append(events, ev)
		tid := ev.Get("trace").Get("traceId")
		if !tid.Truthy() {
			continue
		}
		key := tid.StringValue()
		if seen[key] {
			continue
		}
		seen[key] = true
		trace, err := s.GetTrace(tid)
		if err != nil {
			return d.U, err
		}
		if trace.Truthy() {
			traces = append(traces, trace)
		}
	}
	return d.O(d.F("session", session), d.F("events", d.A(events...)), d.F("traces", d.A(traces...))), nil
}

func (s *Store) updateTimestamp(id, when d.Value) error {
	session, err := s.GetSession(id)
	if err != nil || !session.Truthy() {
		return err
	}
	p, err := s.named("sessions", id)
	if err != nil {
		return err
	}
	session.Set("updatedAt", d.N(math.Max(d.Number(session.Get("updatedAt")), d.Number(when))))
	return s.writeJSON(p, session, 2)
}
