package storage

import (
	"math"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
)

func (s *Store) GetStats() (d.Value, error) {
	logs, err := s.ReadLogs(d.U)
	if err != nil {
		return d.U, err
	}
	traces, err := s.ListTraces(d.U)
	if err != nil {
		return d.U, err
	}
	return d.Stats(logs, traces), nil
}

func (s *Store) GetTimeline(q d.Value) (d.Value, error) {
	limit := d.Coalesce(q.Get("limit"), d.N(100))
	window := d.N(d.Number(limit) * 2)
	events, err := s.ReadEvents(window)
	if err != nil {
		return d.U, err
	}
	logs, err := s.ReadLogs(window)
	if err != nil {
		return d.U, err
	}
	return d.Timeline(events, logs, q), nil
}

func (s *Store) GetHealth() (d.Value, error) {
	logs, err := s.ReadLogs(d.U)
	if err != nil {
		return d.U, err
	}
	traces, err := s.ListTraces(d.U)
	if err != nil {
		return d.U, err
	}
	sessions, err := s.ListSessions()
	if err != nil {
		return d.U, err
	}
	events, err := s.ReadEvents(d.U)
	if err != nil {
		return d.U, err
	}
	latest := d.U
	for _, r := range logs.Items {
		v := r.Get("timestamp")
		if latest.Kind == d.U.Kind {
			latest = v
		} else {
			latest = d.N(math.Max(d.Number(latest), d.Number(v)))
		}
	}
	s.mu.Lock()
	invalid := s.invalid
	s.mu.Unlock()
	return d.O(
		d.F("status", d.S("ok")),
		d.F("schemaVersion", d.S("0.3.0")),
		d.F("dataDir", d.S(s.root)),
		d.F("totalLogs", d.N(float64(len(logs.Items)))),
		d.F("totalTraces", d.N(float64(len(traces.Items)))),
		d.F("totalSessions", d.N(float64(len(sessions.Items)))),
		d.F("totalEvents", d.N(float64(len(events.Items)))),
		d.F("invalidEvents", d.N(float64(invalid))),
		d.F("latestLogTimestamp", latest),
	), nil
}

func (s *Store) GetCompactContext(q d.Value) (d.Value, error) {
	stats, err := s.GetStats()
	if err != nil {
		return d.U, err
	}
	session := d.U
	sid := q.Get("sessionId")
	if sid.Truthy() {
		session, err = s.GetSession(sid)
		if err != nil {
			return d.U, err
		}
	}
	timeline := d.A()
	if !sid.Truthy() || session.Truthy() {
		query := d.O(d.F("sessionId", sid), d.F("limit", d.Coalesce(q.Get("limit"), d.N(20))))
		timeline, err = s.GetTimeline(query)
		if err != nil {
			return d.U, err
		}
	}
	if session.Nullish() {
		session = d.U
	}
	return d.O(
		d.F("session", session),
		d.F("stats", stats),
		d.F("timeline", timeline),
		d.F("recentErrors", stats.Get("recentErrors")),
	), nil
}
