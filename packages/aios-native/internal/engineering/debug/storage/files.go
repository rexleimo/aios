package storage

import (
	"errors"
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"syscall"
)

// Files is the filesystem fault/barrier port. It never substitutes business
// results, so tests exercise the same Store and projections as production.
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

func (OSFiles) Exists(p string) bool { _, e := os.Stat(p); return e == nil }
func (OSFiles) Ensure(p string) error {
	err := os.MkdirAll(p, 0777)
	if err != nil && runtime.GOOS == "windows" {
		for current := p; ; current = filepath.Dir(current) {
			if info, e := os.Stat(current); e == nil && !info.IsDir() {
				return fileError("mkdir", current, syscall.ENOTDIR)
			}
			if filepath.Dir(current) == current {
				break
			}
		}
	}
	return fileError("mkdir", p, err)
}
func (OSFiles) Read(p string) ([]byte, error) {
	b, e := os.ReadFile(p)
	return b, fileError("open", p, e)
}
func (OSFiles) Write(p string, b []byte) error { return fileError("open", p, os.WriteFile(p, b, 0666)) }
func (OSFiles) Append(p string, b []byte) error {
	f, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0666)
	if e != nil {
		return fileError("open", p, e)
	}
	_, e = f.Write(b)
	c := f.Close()
	if e == nil {
		e = c
	}
	return fileError("open", p, e)
}
func (OSFiles) List(p string) ([]string, error) {
	entries, e := os.ReadDir(p)
	r := []string{}
	for _, x := range entries {
		r = append(r, x.Name())
	}
	return r, fileError("scandir", p, e)
}
func (OSFiles) Unlink(p string) error     { return fileError("unlink", p, os.Remove(p)) }
func (OSFiles) RemoveTree(p string) error { return fileError("rm", p, os.RemoveAll(p)) }
func fileError(op, p string, e error) error {
	if e == nil {
		return nil
	}
	code, message := "UNKNOWN", e.Error()
	switch {
	case errors.Is(e, syscall.ENOTDIR):
		code, message = "ENOTDIR", "not a directory"
	case errors.Is(e, os.ErrNotExist):
		code, message = "ENOENT", "no such file or directory"
	case errors.Is(e, os.ErrPermission):
		code, message = "EACCES", "permission denied"
	case errors.Is(e, syscall.EISDIR):
		code, message = "EISDIR", "illegal operation on a directory"
	}
	errno := map[string]int{"ENOENT": -2, "EACCES": -13, "EISDIR": -21, "ENOTDIR": -20}[code]
	if runtime.GOOS == "windows" {
		errno = map[string]int{"ENOENT": -4058, "EACCES": -4092, "EISDIR": -4068, "ENOTDIR": -4052}[code]
	}
	return &d.Exception{Name: "Error", Message: fmt.Sprintf("%s: %s, %s '%s'", code, message, op, p), Code: code, Path: p, Syscall: op, Errno: errno}
}
func (s *Store) path(parts ...string) string {
	all := append([]string{s.root}, parts...)
	for i, p := range all {
		all[i] = text16.UTF8(p)
	}
	return filepath.Join(all...)
}
func (s *Store) named(dir string, id d.Value) string { return s.path(dir, d.Sanitize(id)+".json") }
func (s *Store) read(p string) []byte {
	b, e := s.files.Read(p)
	d.Must(e)
	return []byte(text16.DecodeUTF8(b))
}
func (s *Store) write(p string, v d.Value, indent int) {
	encode := s.encode
	if encode == nil {
		encode = j.Stringify
	}
	b, e := encode(v, indent)
	d.Must(e)
	d.Must(s.files.Write(p, b))
}
func (s *Store) append(p string, v d.Value) {
	encode := s.encode
	if encode == nil {
		encode = j.Stringify
	}
	b, e := encode(v, 0)
	d.Must(e)
	d.Must(s.files.Append(p, append(b, '\n')))
}
func (s *Store) names(dir, ext string) []string {
	p := s.path(dir)
	if !s.files.Exists(p) {
		return []string{}
	}
	names, e := s.files.List(p)
	d.Must(e)
	r := []string{}
	for _, n := range names {
		if strings.HasSuffix(n, ext) {
			r = append(r, n)
		}
	}
	sort.Slice(r, func(a, b int) bool { return slices.Compare(text16.Units(r[a]), text16.Units(r[b])) > 0 })
	return r
}
func (s *Store) get(dir string, id d.Value) d.Value {
	p := s.named(dir, id)
	if !s.files.Exists(p) {
		return d.Null
	}
	v, e := d.Catch(func() d.Value { r, e := j.Parse(s.read(p)); d.Must(e); return r })
	if e != nil {
		return d.Null
	}
	return v
}
func (s *Store) list(dir string, limit d.Value, skipRead bool) d.Value {
	names := s.names(dir, ".json")
	if limit.Kind != j.Undefined {
		n := []d.Value{}
		for _, s := range names {
			n = append(n, d.S(s))
		}
		names = nil
		for _, v := range d.Limit(n, limit).Items {
			names = append(names, v.Text)
		}
	}
	r := []d.Value{}
	for _, name := range names {
		p := s.path(dir, name)
		if skipRead {
			v, e := d.Catch(func() d.Value { x, e := j.Parse(s.read(p)); d.Must(e); return x })
			if e == nil {
				r = append(r, v)
			}
		} else {
			b := s.read(p)
			v, e := j.Parse(b)
			if e == nil {
				r = append(r, v)
			}
		}
	}
	return d.A(r...)
}
