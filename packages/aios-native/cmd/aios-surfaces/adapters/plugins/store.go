// Package plugins persists source-compatible project plugin declarations.
package plugins

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins"
)

type Files interface {
	ReadFile(string) ([]byte, error)
	WriteFile(string, []byte, os.FileMode) error
	Rename(string, string) error
	MkdirAll(string, os.FileMode) error
	EvalSymlinks(string) (string, error)
	Stat(string) (os.FileInfo, error)
}
type LocalFiles struct{}

func (LocalFiles) ReadFile(n string) ([]byte, error)                 { return os.ReadFile(n) }
func (LocalFiles) WriteFile(n string, b []byte, m os.FileMode) error { return os.WriteFile(n, b, m) }
func (LocalFiles) Rename(a, b string) error                          { return os.Rename(a, b) }
func (LocalFiles) MkdirAll(n string, m os.FileMode) error            { return os.MkdirAll(n, m) }
func (LocalFiles) EvalSymlinks(n string) (string, error)             { return filepath.EvalSymlinks(n) }
func (LocalFiles) Stat(n string) (os.FileInfo, error)                { return os.Stat(n) }

type Store struct {
	Root  string
	Files Files
	PID   int
}

func New(root string) Store { return Store{Root: root, Files: LocalFiles{}, PID: os.Getpid()} }
func missing(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
func (s Store) read(name string, fallback *v.Value) (*v.Value, error) {
	file := filepath.Join(s.Root, name)
	raw, err := s.Files.ReadFile(file)
	if err != nil {
		if fallback != nil && missing(err) {
			return fallback.Clone(), nil
		}
		return nil, err
	}
	value, err := v.Parse([]byte(strings.TrimPrefix(string(raw), "\ufeff")))
	if err != nil {
		return nil, fmt.Errorf("%s is not valid JSON", file)
	}
	return value, nil
}
func emptyRegistry() *v.Value {
	return v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("plugins", v.NewArray()))
}
func (s Store) Registry(ctx context.Context, raw bool) (*v.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	doc, err := s.read("config/plugins.json", emptyRegistry())
	if err != nil {
		return nil, err
	}
	if raw {
		return doc, nil
	}
	return p.RegistryView(doc)
}
func (s Store) Manifest(ctx context.Context, dir string) (*v.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(s.Root, dir)
	}
	file := filepath.Join(dir, "manifest.json")
	raw, err := s.Files.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("plugin manifest: %s is not valid JSON or missing", file)
	}
	doc, err := v.Parse([]byte(strings.TrimPrefix(string(raw), "\ufeff")))
	if err != nil {
		return nil, fmt.Errorf("plugin manifest: %s is not valid JSON or missing", file)
	}
	value, err := p.NormalizeManifest(doc)
	if err != nil {
		return nil, fmt.Errorf("plugin manifest: %s failed validation", file)
	}
	return value, nil
}
func (s Store) atomic(name string, value *v.Value, pretty bool) error {
	file := filepath.Join(s.Root, name)
	temp := file + ".tmp-" + strconv.Itoa(s.PID)
	indent := ""
	if pretty {
		indent = "  "
	}
	raw, err := value.Encode(indent, false)
	if err != nil {
		return err
	}
	if err = s.Files.WriteFile(temp, append(raw, '\n'), 0666); err != nil {
		return err
	}
	return s.Files.Rename(temp, file)
}
func (s Store) WriteRegistry(ctx context.Context, entries *v.Value) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.Files.MkdirAll(filepath.Join(s.Root, "config"), 0777); err != nil {
		return err
	}
	return s.atomic("config/plugins.json", v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("plugins", entries)), true)
}
func (s Store) installed(ctx context.Context) []p.Installed {
	entries, err := s.Registry(ctx, false)
	if err != nil {
		return nil
	}
	result := []p.Installed{}
	for _, e := range entries.Items {
		manifest, err := s.Manifest(ctx, e.Get("manifest").Text)
		if err == nil {
			result = append(result, p.Installed{ID: e.Get("id").Text, Dir: e.Get("manifest").Text, Manifest: manifest})
		}
	}
	return result
}
