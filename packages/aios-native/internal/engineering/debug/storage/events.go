package storage

import d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"

func (s *Store) RecordEvent(input d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		s.ensure()
		id := input.Get("eventId")
		if id.Nullish() {
			id = d.S(s.uuid())
		}
		event := d.Event(input, id, s.epoch())
		s.append(s.daily("events"), event)
		if event.Get("sessionId").Truthy() {
			s.updateTimestamp(event.Get("sessionId"), event.Get("timestamp"))
		}
		return event
	})
}
func (s *Store) ReadEvents(limit d.Value) (d.Value, error) {
	return d.Catch(func() d.Value { return s.readRows("events", funcDefault(limit, 1000), true) })
}
