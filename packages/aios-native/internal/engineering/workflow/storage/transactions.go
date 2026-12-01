package storage

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"regexp"
)

var safeID = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

func (s *Store) Journal(id string) (j.Value, error) {
	if !safeID.MatchString(id) {
		return j.Value{}, fmt.Errorf("invalid transaction id")
	}
	raw, err := os.ReadFile(s.Path(".aios", "workflow-activations", "host-transactions", id+".json"))
	if err != nil {
		return j.Value{}, err
	}
	v, err := j.Parse(raw)
	if err != nil {
		return v, err
	}
	for _, key := range []string{"before", "candidate"} {
		if p.S(v.Get(key+"Hash")) != p.Hash(p.Bytes(v.Get(key), 0)) {
			return j.Value{}, fmt.Errorf("workflow transaction payload hash mismatch: %s", key)
		}
	}
	return v, nil
}
func (s *Store) SaveJournal(id string, value j.Value) error {
	if !safeID.MatchString(id) {
		return fmt.Errorf("invalid transaction id")
	}
	for _, key := range []string{"before", "candidate"} {
		value.Set(key+"Hash", j.Str(p.Hash(p.Bytes(value.Get(key), 0))))
	}
	return Atomic(s.Path(".aios", "workflow-activations", "host-transactions", id+".json"), append(p.Bytes(value, 2), '\n'))
}
func (s *Store) CheckReplay(command j.Value) error {
	if err := s.CheckPending(); err != nil {
		return err
	}
	entries, err := os.ReadDir(s.Path(".aios", "workflow-activations", "host-transactions"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	hash := p.Hash(p.Bytes(command, 0))
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		record, err := s.Journal(entry.Name()[:len(entry.Name())-5])
		if err != nil {
			return err
		}
		if p.S(record.Get("operation")) != "hosted-evidence" || p.S(record.Get("inputCommandFingerprint")) != hash {
			continue
		}
		if !p.Equal(record.Get("before"), record.Get("candidate")) {
			return fmt.Errorf("Provider Command was consumed by a retained host transaction; recover its projection instead of resubmitting evidence")
		}
	}
	return nil
}
func (s *Store) CheckPending() error {
	entries, err := os.ReadDir(s.Path(".aios", "workflow-activations", "host-transactions"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		record, err := s.Journal(entry.Name()[:len(entry.Name())-5])
		if err != nil {
			return err
		}
		if !record.Get("childJoined").Bool {
			return fmt.Errorf("workflow publication has an unjoined or uncertain child; recovery cannot mutate authority")
		}
	}
	return nil
}
func (s *Store) Publish(id, kind string, value j.Value) (string, error) {
	if !safeID.MatchString(id) {
		return "", fmt.Errorf("invalid activationId: %s", id)
	}
	var relative string
	switch kind {
	case "agent":
		relative = filepath.Join(".aios", "evidence", "agent-providers", id+".json")
	case "artifacts":
		relative = filepath.Join(".rex-harness", "artifacts", id+".json")
	default:
		return "", fmt.Errorf("unsupported projection artifact kind")
	}
	err := Atomic(s.Path(relative), append(p.Bytes(value, 2), '\n'))
	return "artifact:" + filepath.ToSlash(relative), err
}
func (s *Store) ReadArtifact(id string) (j.Value, error) {
	if !safeID.MatchString(id) {
		return j.Value{}, fmt.Errorf("invalid activationId")
	}
	raw, err := os.ReadFile(s.Path(".rex-harness", "artifacts", id+".json"))
	if os.IsNotExist(err) {
		return p.Of(nil), nil
	}
	if err != nil {
		return j.Value{}, err
	}
	return j.Parse(raw)
}
