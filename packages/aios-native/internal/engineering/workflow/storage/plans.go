// Package storage owns canonical plan IO; reads do not initialize the workspace.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Store struct{ Root string }

func (s *Store) WriteReview(content string) (j.Value, error) {
	relative := ".aios/planning/review.html"
	absolute := s.Path(relative)
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return j.Value{}, err
	}
	if err := os.WriteFile(absolute, []byte(content), 0600); err != nil {
		return j.Value{}, err
	}
	return p.Object("relativePath", relative, "absolutePath", absolute), nil
}
func New(root string) (*Store, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Store{absolute}, nil
}
func (s *Store) Path(parts ...string) string {
	return filepath.Join(append([]string{s.Root}, parts...)...)
}
func (s *Store) Read() j.Value {
	raw, err := os.ReadFile(s.Path(".aios", "planning", "active.json"))
	if err != nil {
		return p.Of(nil)
	}
	v, err := j.Parse(raw)
	if err != nil || v.Kind != j.Object && v.Kind != j.Array {
		return p.Of(nil)
	}
	if v.Get("schemaVersion").Truthy() {
		if err := v.Get("schemaVersion").CheckCoercion(); err != nil {
			return p.Of(nil)
		}
	}
	if !v.Get("schemaVersion").Truthy() || v.Get("schemaVersion").JSNumber() < 2 {
		if err := p.ValidateBuild(v); err != nil {
			return p.Of(nil)
		}
		if !v.Get("objective").Truthy() {
			v.Set("objective", v.Get("title"))
		}
		return p.Build(v)
	}
	return v
}
func (s *Store) Raw() ([]byte, error) { return os.ReadFile(s.Path(".aios", "planning", "active.json")) }
func (s *Store) WithWriter(ctx context.Context, operation func() error) (err error) {
	release, err := lease.Acquire(ctx, s.Root)
	if err != nil {
		return err
	}
	defer func() {
		if e := release(); err == nil {
			err = e
		}
	}()
	return operation()
}
func Atomic(target string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+"."+lease.Token()+".tmp"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(name, target); err != nil {
		return err
	}
	actual, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, raw) {
		return fmt.Errorf("atomic publication readback mismatch")
	}
	return syncDirectory(filepath.Dir(target))
}
func (s *Store) Write(v j.Value) (j.Value, error) {
	if err := p.ValidateTasks(v); err != nil {
		return v, err
	}
	if err := v.Get("schemaVersion").CheckCoercion(); err != nil {
		return v, err
	}
	v = p.NormalizeWrite(v)
	raw := append(p.Bytes(v, 2), '\n')
	if err := Atomic(s.Path(".aios", "planning", "active.json"), raw); err != nil {
		return v, err
	}
	if v.Get("workItemId").Truthy() {
		id, err := p.Canonical(p.S(v.Get("workItemId")))
		if err != nil {
			return v, err
		}
		if err = Atomic(s.Path(".aios", "planning", "plans", id+".json"), raw); err != nil {
			return v, err
		}
	}
	return v, nil
}
func (s *Store) Start(options j.Value) (state j.Value, err error) {
	title := p.Trim(j.First(options.Get("title"), options.Get("objective"), j.Str("Untitled plan")))
	if title == "" {
		title = "Untitled plan"
	}
	id := ""
	if options.Get("workItemId").Truthy() {
		id, err = p.Canonical(p.S(options.Get("workItemId")))
		if err != nil {
			return state, err
		}
	}
	now := p.Now()
	if options.Get("createdAt").Truthy() {
		now = p.S(options.Get("createdAt"))
	}
	name := now[:10] + "-" + p.Slug(p.S(j.First(j.Str(id), j.Str(title)))) + ".md"
	dir := s.Path("docs", "plans")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return state, err
	}
	var file *os.File
	var absolute, relative string
	for i := 1; i <= 1000; i++ {
		candidate := name
		if i > 1 {
			candidate = strings.TrimSuffix(name, ".md") + fmt.Sprintf("-%d.md", i)
		}
		absolute = filepath.Join(dir, candidate)
		file, err = os.OpenFile(absolute, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			relative = "docs/plans/" + candidate
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return state, err
		}
	}
	if file == nil {
		return state, fmt.Errorf("unable to reserve a unique plan path for %s", name)
	}
	defer func() {
		if err != nil {
			_ = file.Close()
			_ = os.Remove(absolute)
		}
	}()
	options.Set("title", j.Str(title))
	options.Set("objective", p.Or(options.Get("objective"), title))
	options.Set("workItemId", j.Str(id))
	options.Set("relativePath", j.Str(relative))
	options.Set("absolutePath", j.Str(absolute))
	options.Set("createdAt", j.Str(now))
	state = p.Build(options)
	if _, err = file.WriteString(text16.UTF8(p.Markdown(state))); err != nil {
		return state, err
	}
	if err = file.Close(); err != nil {
		return state, err
	}
	return s.Write(state)
}
func (s *Store) Open(options j.Value) (j.Value, bool, bool, error) {
	id, err := p.Canonical(p.S(options.Get("workItemId")))
	if err != nil {
		return j.Value{}, false, false, err
	}
	options.Set("workItemId", j.Str(id))
	raw, err := os.ReadFile(s.Path(".aios", "planning", "plans", id+".json"))
	if err == nil {
		stored, e := j.Parse(raw)
		if e == nil && stored.Get("relativePath").Truthy() {
			if _, e = os.Stat(s.Path(p.S(stored.Get("relativePath")))); e == nil {
				stored.Set("updatedAt", j.Str(p.Now()))
				v, e := s.Write(stored)
				return v, false, false, e
			}
		}
	}
	entries, _ := os.ReadDir(s.Path("docs", "plans"))
	names := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), "-"+id+".md") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if len(names) > 0 {
		relative := "docs/plans/" + names[len(names)-1]
		options.Set("relativePath", j.Str(relative))
		options.Set("absolutePath", j.Str(s.Path(relative)))
		options.Set("source", p.Or(options.Get("source"), "aios plan start"))
		v, e := s.Write(p.Build(options))
		return v, false, true, e
	}
	v, e := s.Start(options)
	return v, true, false, e
}
func (s *Store) Status(status, note string, force bool) (j.Value, error) {
	v := s.Read()
	if v.Nullish() {
		return v, fmt.Errorf("no active plan")
	}
	if !p.Includes("active|approved|executing|done|blocked", status) {
		return v, fmt.Errorf("invalid plan status: %s", status)
	}
	if status == "done" && !force {
		gate := p.Gate(v)
		if !gate.Get("ok").Bool {
			parts := []string{}
			for _, x := range gate.Get("reasons").Items {
				parts = append(parts, x.Text)
			}
			return v, fmt.Errorf("cannot mark plan done: %s", strings.Join(parts, "; "))
		}
	}
	v.Set("status", j.Str(status))
	v.Set("note", j.First(j.Str(note), v.Get("note"), j.Str("")))
	v.Set("updatedAt", j.Str(p.Now()))
	return s.Write(v)
}
func (s *Store) Task(id string, options j.Value) (j.Value, error) {
	v := s.Read()
	if v.Nullish() {
		return v, fmt.Errorf("no active plan")
	}
	if err := p.ValidateTasks(v); err != nil {
		return v, err
	}
	tasks := j.Arr()
	found := false
	allDone := true
	for i, t := range p.List(v.Get("tasks")) {
		t = p.NormalizeTask(t, i)
		if p.S(t.Get("id")) == id {
			found = true
			for _, key := range []string{"status", "title", "acceptance", "targets", "allowedWrites", "contextRequirements", "contextCandidateConfirmationId"} {
				value := options.Get(key)
				if value.Kind != j.Undefined && (key != "status" && key != "title" || value.Truthy()) {
					t.Set(key, value)
				}
			}
			t.Set("updatedAt", j.Str(p.Now()))
			t = p.NormalizeTask(t, i)
		}
		if !p.Includes("done|skipped", p.S(t.Get("status"))) {
			allDone = false
		}
		tasks.Items = append(tasks.Items, t)
	}
	if !found {
		return v, fmt.Errorf("task not found: %s", id)
	}
	v.Set("tasks", tasks)
	if p.S(v.Get("status")) != "done" && (allDone || p.S(v.Get("status")) == "active") {
		v.Set("status", j.Str("executing"))
	}
	v.Set("updatedAt", j.Str(p.Now()))
	return s.Write(v)
}
func (s *Store) Evidence(kind, value string) (j.Value, error) {
	v := s.Read()
	if v.Nullish() {
		return v, fmt.Errorf("no active plan")
	}
	item := p.NormalizeEvidence(p.Object("kind", kind, "value", value))
	if !item.Get("value").Truthy() {
		return v, fmt.Errorf("evidence value is required")
	}
	evidence := j.Arr(p.List(v.Get("evidence"))...)
	evidence.Items = append(evidence.Items, item)
	v.Set("evidence", evidence)
	v.Set("updatedAt", j.Str(p.Now()))
	return s.Write(v)
}
