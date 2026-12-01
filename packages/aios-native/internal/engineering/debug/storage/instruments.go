package storage

import (
	"fmt"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (s *Store) GetInstrumentRecord(id d.Value) (d.Value, error) {
	return s.get("instruments", id)
}

func (s *Store) RecordInstrument(id, files d.Value) (d.Value, error) {
	if err := s.ensure(); err != nil {
		return d.U, err
	}
	p, err := s.named("instruments", id)
	if err != nil {
		return d.U, err
	}
	existing, err := s.get("instruments", id)
	if err != nil {
		return d.U, err
	}
	merged := files
	if existing.Truthy() {
		old := existing.Get("files")
		if old.Kind != j.Array {
			return d.U, fmt.Errorf("existing instrument record has invalid files field")
		}
		items := append(append([]d.Value{}, old.Items...), files.Items...)
		unique := make([]d.Value, 0, len(items))
		for _, f := range items {
			fp := f.Get("path")
			found := false
			for _, u := range unique {
				if d.Equal(u.Get("path"), fp) {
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
	record := d.O(
		d.F("sessionId", id),
		d.F("marker", d.S("DH:"+id.JSString())),
		d.F("instrumentedAt", s.epoch()),
		d.F("files", merged),
	)
	if err := s.writeJSON(p, record, 2); err != nil {
		return d.U, err
	}
	return record, nil
}

func (s *Store) ListInstruments(id d.Value) (d.Value, error) {
	rows, err := s.list("instruments", d.U, true)
	if err != nil {
		return d.U, err
	}
	if !id.Truthy() {
		return rows, nil
	}
	result := []d.Value{}
	for _, v := range rows.Items {
		if d.Equal(v.Get("sessionId"), id) {
			result = append(result, v)
		}
	}
	return d.A(result...), nil
}
