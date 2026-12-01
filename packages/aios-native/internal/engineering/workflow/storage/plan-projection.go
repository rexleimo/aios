package storage

import (
	"fmt"
	"os"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (s *Store) KeyedSnapshot(state j.Value) j.Value {
	if !state.Get("workItemId").Truthy() {
		return p.Object("state", "unkeyed")
	}
	id, err := p.Canonical(p.S(state.Get("workItemId")))
	if err != nil {
		return p.Object("state", "invalid")
	}
	target := s.Path(".aios", "planning", "plans", id+".json")
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return p.Object("state", "missing")
	}
	if err != nil {
		return p.Object("state", "inaccessible")
	}
	if info.IsDir() {
		return p.Object("state", "directory")
	}
	if !info.Mode().IsRegular() {
		return p.Object("state", "other")
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return p.Object("state", "inaccessible")
	}
	return p.Object("state", "file", "hash", p.Hash(raw))
}

// PublishPlanImage checks both current images before changing either one. A
// failed keyed write keeps the original source-compatible active partial write.
func (s *Store) PublishPlanImage(step j.Value) error {
	before, after := step.Get("before"), step.Get("after")
	raw, err := s.Raw()
	if err != nil {
		return err
	}
	currentHash := p.Hash(raw)
	beforeHash := p.Hash(append(p.Bytes(before, 2), '\n'))
	if step.Get("beforeHash").Kind == j.String {
		beforeHash = step.Get("beforeHash").Text
	}
	afterBytes := append(p.Bytes(after, 2), '\n')
	afterHash := p.Hash(afterBytes)
	if currentHash != beforeHash && currentHash != afterHash {
		return fmt.Errorf("active plan differs from prepared projection images")
	}
	snapshot := s.KeyedSnapshot(after)
	expected := step.Get("keyedBefore")
	keyedAfter := p.S(snapshot.Get("state")) == "file" && p.S(snapshot.Get("hash")) == afterHash
	compatible := p.Equal(snapshot, expected) || p.S(snapshot.Get("state")) == "missing" && p.Includes("missing|directory", p.S(expected.Get("state")))
	if !keyedAfter && !compatible {
		return fmt.Errorf("keyed plan differs from prepared projection images")
	}
	if currentHash == beforeHash {
		if err = Atomic(s.Path(".aios", "planning", "active.json"), afterBytes); err != nil {
			return err
		}
	}
	if after.Get("workItemId").Truthy() && !keyedAfter {
		id, err := p.Canonical(p.S(after.Get("workItemId")))
		if err != nil {
			return err
		}
		return Atomic(s.Path(".aios", "planning", "plans", id+".json"), afterBytes)
	}
	return nil
}
