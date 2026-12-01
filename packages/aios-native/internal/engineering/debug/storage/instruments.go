package storage

import (
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (s *Store) GetInstrumentRecord(id d.Value) (d.Value, error) {
	return d.Catch(func() d.Value { return s.get("instruments", id) })
}
func (s *Store) RecordInstrument(id, files d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		s.ensure()
		existing := s.get("instruments", id)
		merged := files
		if existing.Truthy() {
			old := d.Property(existing, "files")
			if old.Kind != j.Array {
				panic(fmt.Errorf("existing.files is not iterable"))
			}
			items := append(append([]d.Value{}, old.Items...), files.Items...)
			unique := []d.Value{}
			for _, f := range items {
				path := d.Property(f, "path")
				found := false
				for _, u := range unique {
					if d.Equal(d.Property(u, "path"), path) {
						found = true
						break
					}
				}
				if !found {
					unique = append(unique, f)
				}
			}
			merged = d.A(unique...)
		}
		record := d.O(d.F("sessionId", id), d.F("marker", d.S("DH:"+id.JSString())), d.F("instrumentedAt", s.epoch()), d.F("files", merged))
		s.write(s.named("instruments", id), record, 2)
		return record
	})
}
func (s *Store) ListInstruments(id d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		rows := s.list("instruments", d.U, true)
		if !id.Truthy() {
			return rows
		}
		result := []d.Value{}
		for _, v := range rows.Items {
			x, e := d.Catch(func() d.Value { return d.Property(v, "sessionId") })
			if e == nil && d.Equal(x, id) {
				result = append(result, v)
			}
		}
		return d.A(result...)
	})
}
