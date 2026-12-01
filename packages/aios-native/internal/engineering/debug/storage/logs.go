package storage

import (
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

func (s *Store) WriteLog(entry d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		s.ensure()
		s.append(s.daily("logs"), entry)
		if id := d.Optional(d.Property(entry, "trace"), "traceId"); id.Truthy() {
			s.debounce(id)
		}
		return d.U
	})
}
func (s *Store) ReadLogs(limit d.Value) (d.Value, error) {
	return d.Catch(func() d.Value { return s.readRows("logs", funcDefault(limit, 1000), false) })
}
func funcDefault(v d.Value, n float64) d.Value {
	if v.Kind == j.Undefined {
		return d.N(n)
	}
	return v
}
func (s *Store) readRows(dir string, limit d.Value, events bool) d.Value {
	rows := []d.Value{}
	for _, name := range s.names(dir, ".jsonl") {
		text := text16.DecodeUTF8(s.read(s.path(dir, name)))
		for _, line := range strings.Split(text, "\n") {
			if text16.TrimSpace(line) == "" {
				continue
			}
			v, e := j.Parse([]byte(line))
			if e != nil {
				if events {
					s.mu.Lock()
					s.invalid++
					s.mu.Unlock()
				}
				continue
			}
			rows = append(rows, v)
			if !events && float64(len(rows)) >= d.Number(limit) {
				break
			}
		}
		if float64(len(rows)) >= d.Number(limit) {
			break
		}
	}
	return d.Limit(rows, limit)
}
func (s *Store) SearchLogs(q d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		limit := d.Coalesce(q.Get("limit"), d.N(100))
		factor := 5.0
		if q.Get("since").Truthy() {
			factor = 10
		}
		rows := s.Virtual("readLogs", d.N(d.Number(limit)*factor))
		return d.Search(rows.Items, q)
	})
}
func (s *Store) ClearLogs(cutoff d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		if !s.files.Exists(s.path("logs")) {
			return d.U
		}
		if !cutoff.Truthy() {
			d.Must(s.files.RemoveTree(s.path("logs")))
			d.Must(s.files.RemoveTree(s.path("traces")))
			return d.U
		}
		names, e := s.files.List(s.path("logs"))
		d.Must(e)
		for _, name := range names {
			if !strings.HasSuffix(name, ".jsonl") {
				continue
			}
			p := s.path("logs", name)
			kept := []string{}
			for _, line := range strings.Split(text16.DecodeUTF8(s.read(p)), "\n") {
				if text16.TrimSpace(line) == "" {
					continue
				}
				v, e := j.Parse([]byte(line))
				if e != nil {
					continue
				}
				ok, e := d.Catch(func() d.Value { return d.B(d.AtLeast(d.Property(v, "timestamp"), cutoff)) })
				if e == nil && ok.Bool {
					kept = append(kept, line)
				}
			}
			if len(kept) == 0 {
				d.Must(s.files.Unlink(p))
			} else {
				d.Must(s.files.Write(p, []byte(strings.Join(kept, "\n")+"\n")))
			}
		}
		return d.U
	})
}
