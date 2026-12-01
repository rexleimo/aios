// Package maintenance owns storage migration, derived output and explicit repair.
// Canonical files and authority remain owned by Store.
package maintenance

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type ConfigStatus struct {
	Exists bool   `json:"exists"`
	Path   string `json:"path"`
	Error  string `json:"error,omitempty"`
}
type Count struct {
	Exists    bool   `json:"exists"`
	Records   int    `json:"records"`
	Malformed int    `json:"malformed"`
	Path      string `json:"path"`
}
type DerivedStatus struct {
	Exists bool   `json:"exists"`
	Path   string `json:"path"`
}
type StatusResult struct {
	Active    string       `json:"active"`
	Supported []string     `json:"supported"`
	Config    ConfigStatus `json:"config"`
	Available struct {
		Split Count `json:"split"`
		File  Count `json:"file"`
	} `json:"available"`
	Derived struct {
		Split DerivedStatus `json:"split"`
		File  DerivedStatus `json:"file"`
	} `json:"derived"`
}

func Status(ctx context.Context, s *store.Store) (StatusResult, error) {
	view, err := s.StorageView(ctx)
	if err != nil {
		return StatusResult{}, err
	}
	out := StatusResult{Active: view.Active, Supported: []string{"split", "file"}, Config: ConfigStatus{Exists: view.Config.Exists, Path: view.Config.Path}}
	if view.ConfigError != nil {
		out.Config.Error = configError(view.Config, view.ConfigError).Error()
	}
	for i, count := range []store.StoreCount{view.Split, view.File} {
		c := Count{count.Exists, count.Records, count.Malformed, count.Path}
		if i == 0 {
			out.Available.Split = c
		} else {
			out.Available.File = c
		}
	}
	for i, storage := range out.Supported {
		dir := filepath.Join(s.MemoRoot, "derived", storage)
		status := DerivedStatus{exists(filepath.Join(dir, "manifest.json")), dir}
		if i == 0 {
			out.Derived.Split = status
		} else {
			out.Derived.File = status
		}
	}
	return out, nil
}

func configError(config store.StorageConfig, err error) error {
	if config.ParseError != nil {
		return fmt.Errorf("Invalid memo storage config at %s: %s", config.Path, value.JSONError(config.Raw, config.ParseError))
	}
	return err
}
func selected(s *store.Store, storage string) (string, error) {
	if storage != "" {
		return store.NormalizeStorage(storage)
	}
	config, err := s.ReadStorageConfig()
	if err != nil {
		return "", configError(config, err)
	}
	return config.Active, nil
}
func exists(file string) bool { _, err := os.Stat(file); return err == nil }
func readText(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return "", nil
	}
	return text16.DecodeUTF8(raw), err
}
func writeText(file, content string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(text16.UTF8(content)), 0644)
}
func atomicText(file, content string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".memo-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(text16.UTF8(content))
	closed := f.Close()
	if err != nil {
		return err
	}
	if closed != nil {
		return closed
	}
	return os.Rename(f.Name(), file)
}
func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
