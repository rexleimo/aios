package storage

import d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"

func (s *Store) RecordEvent(input d.Value) (d.Value, error) {
	if err := s.ensure(); err != nil {
		return d.U, err
	}
	id := input.Get("eventId")
	if id.Nullish() {
		id = d.S(s.uuid())
	}
	event := d.Event(input, id, s.epoch())
	if err := s.appendJSONL(s.daily("events"), event); err != nil {
		return d.U, err
	}
	if sid := event.Get("sessionId"); sid.Truthy() {
		if err := s.updateTimestamp(sid, event.Get("timestamp")); err != nil {
			return d.U, err
		}
	}
	return event, nil
}

func (s *Store) ReadEvents(limit d.Value) (d.Value, error) {
	return s.readRows("events", defaultNum(limit, 1000), true)
}
