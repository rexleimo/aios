// Package context manages durable, inactive proposals and explicit confirmations.
package context

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Candidates struct{ Store storage.PublicationIO }

func (c Candidates) Read(id string) (j.Value, error) { return c.read(id) }

func (c Candidates) path(id string) string {
	return c.Store.ContextPath(id)
}
func (c Candidates) read(id string) (j.Value, error) {
	raw, err := c.Store.ReadContext(id)
	if os.IsNotExist(err) {
		return p.Of(nil), nil
	}
	if err != nil {
		return j.Value{}, fmt.Errorf("unable to read context candidate: %w", err)
	}
	v, err := j.Parse(raw)
	if err != nil {
		return v, fmt.Errorf("unable to read context candidate: %w", err)
	}
	if p.S(v.Get("kind")) != "aios.planning.context-candidate" || p.S(v.Get("taskId")) != id {
		return p.Of(nil), nil
	}
	return v, nil
}
func (c Candidates) save(id string, v j.Value) error {
	return c.Store.PublishContext(id, v)
}
func (c Candidates) lock(ctx context.Context, id string, operation func() (j.Value, error)) (j.Value, error) {
	target := filepath.Join(filepath.Dir(c.path(id)), ".locks", filepath.Base(c.path(id))+".lock")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return j.Value{}, err
	}
	token := lease.Token()
	deadline := time.Now().Add(45 * time.Second)
	for {
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			_, err = f.Write(append(p.Bytes(p.Object("lockId", token, "pid", os.Getpid(), "acquiredAt", p.Now()), 0), '\n'))
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
			if err != nil {
				_ = os.Remove(target)
				return j.Value{}, err
			}
			break
		}
		if !os.IsExist(err) {
			return j.Value{}, err
		}
		if time.Now().After(deadline) {
			return j.Value{}, fmt.Errorf("context candidate confirmation lock timed out: %s", id)
		}
		select {
		case <-ctx.Done():
			return j.Value{}, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	defer func() {
		raw, err := os.ReadFile(target)
		if err == nil {
			v, _ := j.Parse(raw)
			if p.S(v.Get("lockId")) == token {
				_ = os.Remove(target)
			}
		}
	}()
	return operation()
}
func contained(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}
func (c Candidates) ref(raw string) string {
	v := strings.TrimPrefix(strings.ReplaceAll(text16.TrimSpace(raw), "\\", "/"), "./")
	if v == "" || filepath.IsAbs(v) || regexp.MustCompile(`^[A-Za-z]:[/\\]|^[/\\]{2}`).MatchString(v) {
		return ""
	}
	absolute := c.Store.Path(v)
	if !contained(c.Store.RootPath(), absolute) {
		return ""
	}
	relative, _ := filepath.Rel(c.Store.RootPath(), absolute)
	return filepath.ToSlash(relative)
}
func (c Candidates) refs(raw j.Value) (j.Value, error) {
	out := j.Arr()
	seen := map[string]bool{}
	for _, x := range p.List(raw) {
		s := c.ref(p.S(x))
		if s != "" && !seen[s] {
			seen[s] = true
			out.Items = append(out.Items, j.Str(s))
		}
	}
	collator, err := icu.New()
	if err != nil {
		return out, err
	}
	defer collator.Close()
	sort.SliceStable(out.Items, func(i, k int) bool { return collator.Compare(out.Items[i].Text, out.Items[k].Text) < 0 })
	return out, nil
}
func (c Candidates) readable(ref string) bool {
	root, err := filepath.EvalSymlinks(c.Store.RootPath())
	if err != nil {
		root = c.Store.RootPath()
	}
	target, err := filepath.EvalSymlinks(c.Store.Path(ref))
	if err != nil || !contained(root, target) {
		return false
	}
	info, err := os.Stat(target)
	return err == nil && info.Mode().IsRegular()
}
func taskFor(state j.Value, id string) (j.Value, error) {
	for i, t := range p.List(state.Get("tasks")) {
		if p.S(t.Get("id")) == id {
			return p.NormalizeTask(t, i), nil
		}
	}
	return j.Value{}, fmt.Errorf("task not found: %s", id)
}
func stable(v j.Value) j.Value {
	if v.Kind == j.Object {
		out := j.Obj()
		keys := v.Keys()
		sort.Slice(keys, func(i, k int) bool { return slices.Compare(text16.Units(keys[i]), text16.Units(keys[k])) < 0 })
		for _, key := range keys {
			out.Set(key, stable(v.Get(key)))
		}
		return out
	}
	if v.Kind == j.Array {
		out := j.Arr()
		for _, x := range v.Items {
			out.Items = append(out.Items, stable(x))
		}
		return out
	}
	return v
}
func fingerprint(state, task, targets j.Value) string {
	requirements := j.Arr()
	for _, x := range p.List(task.Get("contextRequirements")) {
		requirements.Items = append(requirements.Items, p.Object("ref", x.Get("ref"), "reason", x.Get("reason"), "required", x.Get("required")))
	}
	return p.Hash(p.Bytes(stable(p.Object("plan", p.Object("relativePath", p.Or(state.Get("relativePath"), ""), "sessionId", p.Or(state.Get("sessionId"), ""), "schemaVersion", j.Num(p.Or(state.Get("schemaVersion"), 0).JSNumber())), "task", p.Object("id", task.Get("id"), "title", task.Get("title"), "targets", task.Get("targets"), "allowedWrites", task.Get("allowedWrites"), "contextRequirements", requirements, "contextCandidateConfirmationId", p.Or(task.Get("contextCandidateConfirmationId"), ""), "updatedAt", p.Or(task.Get("updatedAt"), "")), "proposedTargets", targets)), 0))
}
func (c Candidates) Propose(ctx context.Context, id string, targets j.Value, by string) (j.Value, error) {
	return c.ProposeLimited(ctx, id, targets, by, 12)
}
func (c Candidates) ProposeLimited(ctx context.Context, id string, targets j.Value, by string, maximum int) (j.Value, error) {
	maximum = max(1, min(50, maximum))
	return c.lock(ctx, id, func() (j.Value, error) {
		existing, err := c.read(id)
		if err != nil {
			return j.Value{}, err
		}
		if p.S(existing.Get("status")) == "confirming" {
			return j.Value{}, fmt.Errorf("context candidate confirmation is in progress: %s", id)
		}
		state := c.Store.Read()
		if state.Nullish() {
			return j.Value{}, fmt.Errorf("no active plan")
		}
		task, err := taskFor(state, id)
		if err != nil {
			return j.Value{}, err
		}
		if len(p.List(targets)) == 0 {
			targets = task.Get("targets")
		}
		targets, err = c.refs(targets)
		if err != nil {
			return j.Value{}, err
		}
		if len(targets.Items) == 0 {
			return j.Value{}, fmt.Errorf("context candidate proposal requires one or more workspace-relative targets")
		}
		candidates, codemap, err := c.derive(targets, maximum)
		if err != nil {
			return j.Value{}, err
		}
		fp := fingerprint(state, task, targets)
		candidateRefs := j.Arr()
		for _, x := range candidates.Items {
			candidateRefs.Items = append(candidateRefs.Items, x.Get("ref"))
		}
		proposalID := p.Hash(p.Bytes(stable(p.Object("fingerprint", fp, "candidates", candidateRefs)), 0))[:24]
		now := p.Now()
		proposal := p.Object("schemaVersion", 1, "kind", "aios.planning.context-candidate", "proposalId", "context-candidate:"+proposalID, "status", "proposed", "createdAt", now, "updatedAt", now, "proposedBy", p.Trim(p.Or(j.Str(by), "unknown")), "plan", p.Object("relativePath", p.Or(state.Get("relativePath"), ""), "sessionId", p.Or(state.Get("sessionId"), ""), "taskFingerprint", fp), "taskId", task.Get("id"), "proposedTargets", targets, "candidates", candidates, "codemap", codemap)
		return proposal, c.save(id, proposal)
	})
}
func (c Candidates) Run(ctx context.Context, options j.Value) (j.Value, error) {
	id := p.S(j.First(options.Get("taskId"), options.Get("title")))
	if id == "" {
		return j.Value{}, fmt.Errorf("plan task requires task id (first arg or --task-id)")
	}
	if options.Get("proposeContext").Truthy() && options.Get("confirmContextCandidates").Truthy() {
		return j.Value{}, fmt.Errorf("plan task cannot propose and confirm context candidates in one command")
	}
	if options.Get("proposeContext").Truthy() {
		v, err := c.Propose(ctx, id, options.Get("targets"), "cli:aios-plan-task")
		return p.Object("proposal", v, "confirmationRequired", true), err
	}
	return c.Confirm(ctx, id, options.Get("candidateRefs"), p.S(p.Or(options.Get("confirmedBy"), "human-cli")))
}
