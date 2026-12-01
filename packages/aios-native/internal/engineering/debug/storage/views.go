package storage

import (
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"math"
)

func (s *Store) GetStats() (d.Value, error) {
	return d.Catch(func() d.Value { return d.Stats(s.Virtual("readLogs"), s.Virtual("listTraces")) })
}
func (s *Store) GetTimeline(q d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		if q.Kind == d.Null.Kind {
			d.Property(q, "limit")
		}
		limit := d.Coalesce(q.Get("limit"), d.N(100))
		return d.Timeline(s.Virtual("readEvents", d.N(d.Number(limit)*2)), s.Virtual("readLogs", d.N(d.Number(limit)*2)), q)
	})
}
func (s *Store) GetHealth() (d.Value, error) {
	return d.Catch(func() d.Value {
		logs := s.Virtual("readLogs")
		traces := s.Virtual("listTraces")
		sessions := s.Virtual("listSessions")
		events := s.Virtual("readEvents")
		latest := d.U
		for _, r := range logs.Items {
			v := d.Property(r, "timestamp")
			if latest.Kind == d.U.Kind {
				latest = v
			} else {
				latest = d.N(math.Max(d.Number(latest), d.Number(v)))
			}
		}
		s.mu.Lock()
		invalid := s.invalid
		s.mu.Unlock()
		return d.O(d.F("status", d.S("ok")), d.F("schemaVersion", d.S("0.3.0")), d.F("dataDir", d.S(s.root)), d.F("totalLogs", d.N(float64(len(logs.Items)))), d.F("totalTraces", d.N(float64(len(traces.Items)))), d.F("totalSessions", d.N(float64(len(sessions.Items)))), d.F("totalEvents", d.N(float64(len(events.Items)))), d.F("invalidEvents", d.N(float64(invalid))), d.F("latestLogTimestamp", latest))
	})
}
func (s *Store) GetCompactContext(q d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		stats := s.Virtual("getStats")
		if q.Kind == d.Null.Kind {
			d.Property(q, "sessionId")
		}
		session := d.U
		sid := q.Get("sessionId")
		if sid.Truthy() {
			session = s.Virtual("getSession", sid)
		}
		timeline := d.A()
		if !sid.Truthy() || session.Truthy() {
			query := d.O(d.F("sessionId", sid), d.F("limit", d.Coalesce(q.Get("limit"), d.N(20))))
			timeline = s.Virtual("getTimeline", query)
		}
		if session.Nullish() {
			session = d.U
		}
		return d.O(d.F("session", session), d.F("stats", stats), d.F("timeline", timeline), d.F("recentErrors", stats.Get("recentErrors")))
	})
}
