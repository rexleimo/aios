package storage

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// Files is the filesystem port used by Store and cleanup tests.
type Files interface {
	Exists(string) bool
	Ensure(string) error
	Read(string) ([]byte, error)
	Write(string, []byte) error
	Append(string, []byte) error
	List(string) ([]string, error)
	Unlink(string) error
	RemoveTree(string) error
}

type OSFiles struct{}

func (OSFiles) Exists(p string) bool { _, err := os.Stat(p); return err == nil }
func (OSFiles) Ensure(p string) error {
	return os.MkdirAll(p, 0755)
}
func (OSFiles) Read(p string) ([]byte, error)  { return os.ReadFile(p) }
func (OSFiles) Write(p string, b []byte) error { return os.WriteFile(p, b, 0644) }
func (OSFiles) Unlink(p string) error          { return os.Remove(p) }
func (OSFiles) RemoveTree(p string) error      { return os.RemoveAll(p) }
func (OSFiles) Append(p string, b []byte) error {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(b)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}
func (OSFiles) List(p string) ([]string, error) {
	entries, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}

func (s *Store) path(parts ...string) string {
	all := make([]string, 0, len(parts)+1)
	all = append(all, s.root)
	all = append(all, parts...)
	return filepath.Join(all...)
}

func (s *Store) named(dir string, id d.Value) (string, error) {
	clean, err := d.Sanitize(id)
	if err != nil {
		return "", err
	}
	return s.path(dir, clean+".json"), nil
}

func (s *Store) writeJSON(p string, v d.Value, indent int) error {
	b, err := j.Stringify(v, indent)
	if err != nil {
		return err
	}
	return s.files.Write(p, b)
}

func (s *Store) appendJSONL(p string, v d.Value) error {
	b, err := j.Stringify(v, 0)
	if err != nil {
		return err
	}
	return s.files.Append(p, append(b, '\n'))
}

func (s *Store) names(dir, ext string) ([]string, error) {
	p := s.path(dir)
	if !s.files.Exists(p) {
		return []string{}, nil
	}
	entries, err := s.files.List(p)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(entries))
	for _, name := range entries {
		if strings.HasSuffix(name, ext) {
			result = append(result, name)
		}
	}
	sort.Slice(result, func(a, b int) bool { return result[a] > result[b] })
	return result, nil
}

func (s *Store) get(dir string, id d.Value) (d.Value, error) {
	p, err := s.named(dir, id)
	if err != nil {
		return d.U, err
	}
	if !s.files.Exists(p) {
		return d.Null, nil
	}
	raw, err := s.files.Read(p)
	if err != nil {
		return d.Null, nil
	}
	v, err := j.Parse(raw)
	if err != nil {
		return d.Null, nil
	}
	return v, nil
}

func (s *Store) list(dir string, limit d.Value, skipReadErrors bool) (d.Value, error) {
	names, err := s.names(dir, ".json")
	if err != nil {
		return d.U, err
	}
	if limit.Kind != j.Undefined {
		n := int(d.Number(limit))
		if n < 0 {
			n = 0
		}
		if n < len(names) {
			names = names[:n]
		}
	}
	rows := make([]d.Value, 0, len(names))
	for _, name := range names {
		raw, readErr := s.files.Read(s.path(dir, name))
		if readErr != nil {
			if skipReadErrors {
				continue
			}
			return d.U, readErr
		}
		v, parseErr := j.Parse(raw)
		if parseErr == nil {
			rows = append(rows, v)
		}
	}
	return d.A(rows...), nil
}
