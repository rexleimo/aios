package storage

import (
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"sort"
	"time"
)

func (s *Store) WriteTrace(trace d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		s.ensure()
		s.write(s.named("traces", d.Property(trace, "traceId")), trace, 2)
		return d.U
	})
}
func (s *Store) GetTrace(id d.Value) (d.Value, error) {
	return d.Catch(func() d.Value { return s.get("traces", id) })
}
func (s *Store) ListTraces(limit d.Value) (d.Value, error) {
	return d.Catch(func() d.Value { return s.list("traces", funcDefault(limit, 50), false) })
}
func (s *Store) debounce(id d.Value) {
	key := id.JSString()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	generation := s.sequence
	order := generation
	if old, ok := s.traces[key]; ok {
		old.timer.Stop()
		order = old.order
	}
	if s.closing {
		return
	}
	p := pending{id: id, generation: generation, order: order}
	p.timer = s.after(200*time.Millisecond, func() {
		s.mu.Lock()
		p, ok := s.traces[key]
		if !ok || p.generation != generation {
			s.mu.Unlock()
			return
		}
		delete(s.traces, key)
		s.running.Add(1)
		s.mu.Unlock()
		defer s.running.Done()
		s.materialize(id)
	})
	s.traces[key] = p
}
func (s *Store) materialize(id d.Value) {
	_, _ = d.Catch(func() d.Value {
		rows := s.Virtual("readLogs", d.N(10000))
		trace := d.Materialize(rows.Items, id)
		if !trace.Nullish() {
			s.Virtual("writeTrace", trace)
		}
		return d.U
	})
}
func (s *Store) FlushPendingTraces() (d.Value, error) {
	s.mu.Lock()
	snapshot := []pending{}
	for _, p := range s.traces {
		p.timer.Stop()
		snapshot = append(snapshot, p)
	}
	s.traces = map[string]pending{}
	s.mu.Unlock()
	// Snapshot in original insertion order, including resets of existing keys.
	sort.Slice(snapshot, func(i, j int) bool { return snapshot[i].order < snapshot[j].order })
	for _, p := range snapshot {
		s.materialize(p.id)
	}
	s.running.Wait()
	return d.U, nil
}
