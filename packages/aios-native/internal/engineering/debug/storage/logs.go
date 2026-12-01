package storage

import (
	"strings"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func defaultNum(v d.Value, fallback float64) d.Value {
	if v.Kind == j.Undefined {
		return d.N(fallback)
	}
	return v
}

func (s *Store) WriteLog(entry d.Value) (d.Value, error) {
	if err := s.ensure(); err != nil {
		return d.U, err
	}
	if err := s.appendJSONL(s.daily("logs"), entry); err != nil {
		return d.U, err
	}
	if id := entry.Get("trace").Get("traceId"); id.Truthy() {
		s.debounce(id)
	}
	return d.U, nil
}

func (s *Store) ReadLogs(limit d.Value) (d.Value, error) {
	return s.readRows("logs", defaultNum(limit, 1000), false)
}

func (s *Store) readRows(dir string, limit d.Value, countInvalid bool) (d.Value, error) {
	names, err := s.names(dir, ".jsonl")
	if err != nil {
		return d.U, err
	}
	capLimit := d.Number(limit)
	rows := []d.Value{}
	for _, name := range names {
		raw, err := s.files.Read(s.path(dir, name))
		if err != nil {
			return d.U, err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			v, parseErr := j.Parse([]byte(line))
			if parseErr != nil {
				if countInvalid {
					s.mu.Lock()
					s.invalid++
					s.mu.Unlock()
				}
				continue
			}
			rows = append(rows, v)
			if !countInvalid && float64(len(rows)) >= capLimit {
				break
			}
		}
		if float64(len(rows)) >= capLimit {
			break
		}
	}
	return d.Limit(rows, limit), nil
}

func (s *Store) SearchLogs(q d.Value) (d.Value, error) {
	limit := d.Coalesce(q.Get("limit"), d.N(100))
	factor := 5.0
	if q.Get("since").Truthy() {
		factor = 10
	}
	rows, err := s.ReadLogs(d.N(d.Number(limit) * factor))
	if err != nil {
		return d.U, err
	}
	return d.Search(rows.Items, q), nil
}

func (s *Store) ClearLogs(cutoff d.Value) (d.Value, error) {
	if !s.files.Exists(s.path("logs")) {
		return d.U, nil
	}
	if !cutoff.Truthy() {
		if err := s.files.RemoveTree(s.path("logs")); err != nil {
			return d.U, err
		}
		if err := s.files.RemoveTree(s.path("traces")); err != nil {
			return d.U, err
		}
		return d.U, nil
	}
	names, err := s.files.List(s.path("logs"))
	if err != nil {
		return d.U, err
	}
	cutoffNum := d.Number(cutoff)
	for _, name := range names {
		if !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		p := s.path("logs", name)
		raw, err := s.files.Read(p)
		if err != nil {
			return d.U, err
		}
		kept := []string{}
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			v, parseErr := j.Parse([]byte(line))
			if parseErr != nil {
				continue
			}
			if d.Number(v.Get("timestamp")) >= cutoffNum {
				kept = append(kept, line)
			}
		}
		if len(kept) == 0 {
			if err := s.files.Unlink(p); err != nil {
				return d.U, err
			}
		} else {
			if err := s.files.Write(p, []byte(strings.Join(kept, "\n")+"\n")); err != nil {
				return d.U, err
			}
		}
	}
	return d.U, nil
}
