package storage

import (
	"sort"
	"time"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
)

func (s *Store) WriteTrace(trace d.Value) (d.Value, error) {
	if err := s.ensure(); err != nil {
		return d.U, err
	}
	p, err := s.named("traces", trace.Get("traceId"))
	if err != nil {
		return d.U, err
	}
	if err := s.writeJSON(p, trace, 2); err != nil {
		return d.U, err
	}
	return d.U, nil
}

func (s *Store) GetTrace(id d.Value) (d.Value, error) {
	return s.get("traces", id)
}

func (s *Store) ListTraces(limit d.Value) (d.Value, error) {
	return s.list("traces", defaultNum(limit, 50), false)
}

func (s *Store) debounce(id d.Value) {
	key := id.StringValue()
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
		cur, ok := s.traces[key]
		if !ok || cur.generation != generation {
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
	rows, err := s.ReadLogs(d.N(10000))
	if err != nil {
		return
	}
	trace, err := d.Materialize(rows.Items, id)
	if err != nil || trace.Nullish() {
		return
	}
	_, _ = s.WriteTrace(trace)
}

func (s *Store) FlushPendingTraces() (d.Value, error) {
	s.mu.Lock()
	snapshot := make([]pending, 0, len(s.traces))
	for _, p := range s.traces {
		p.timer.Stop()
		snapshot = append(snapshot, p)
	}
	s.traces = map[string]pending{}
	s.mu.Unlock()
	sort.Slice(snapshot, func(i, j int) bool { return snapshot[i].order < snapshot[j].order })
	for _, p := range snapshot {
		s.materialize(p.id)
	}
	s.running.Wait()
	return d.U, nil
}
