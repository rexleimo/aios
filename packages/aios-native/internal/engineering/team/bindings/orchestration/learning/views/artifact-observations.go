package views

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/hud"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type artifactIndex struct {
	at, mtime                int64
	names, dispatchNames     []string
	latestName, dispatchName string
	latest, dispatch         j.Value
}

func (o *Operations) clock() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}
func (o *Operations) dispatchSummary(ctx context.Context, data *store.Store, session, provider string, meta j.Value, includeHindsight bool) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	dispatch, refs, artifacts, err := o.dispatchArtifacts(ctx, data, session, 6)
	if err != nil {
		return j.Value{}, err
	}
	candidate, _, err := o.candidateArtifacts(ctx, data, session, 0)
	if err != nil {
		return j.Value{}, err
	}
	quality := o.files.Tail(data.SessionPaths(session).Events, 400000, true)
	hindsight := j.Value{Kind: j.Null}
	if includeHindsight {
		// Hindsight's optional JSON reader ignores absent files but rejects malformed
		// JSON. Summary catches that failure; ordinary HUD artifact readers stay safe.
		readable := true
		if len(refs) >= 2 {
			for _, ref := range refs {
				relative := text(ref.Get("artifactPath"))
				if object(artifacts[relative]) {
					continue
				}
				raw, readErr := os.ReadFile(filepath.Join(data.WorkspaceRoot, filepath.FromSlash(relative)))
				if os.IsNotExist(readErr) {
					continue
				}
				if readErr != nil {
					readable = false
					break
				}
				if _, parseErr := j.Parse([]byte(text16.DecodeUTF8(raw))); parseErr != nil {
					readable = false
					break
				}
			}
		}
		if readable {
			hindsight, err = learning.Hindsight(ctx, meta, refs, artifacts, o.Registry, o.clock())
			if err != nil {
				return j.Value{}, err
			}
		}
	}
	return j.Obj(j.Field("latestDispatch", dispatch), j.Field("latestSkillCandidate", candidate), j.Field("latestQualityGate", quality), j.Field("dispatchHindsight", hindsight), j.Field("dispatchFixHint", learning.DispatchFixHint(session, hindsight, text(dispatch.Get("artifactPath")), o.clock()))), nil
}

type artifactCache struct {
	mu      sync.Mutex
	entries map[string]*artifactIndex
	order   []string
}

func artifactName(raw, prefix string) bool {
	value := []byte(text16.TrimSpace(raw))
	for i, b := range value {
		if b >= 'A' && b <= 'Z' {
			value[i] = b + ('a' - 'A')
		}
	}
	name := string(value)
	return strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".json") && !strings.ContainsAny(name, "\r\n\u2028\u2029")
}
func (c *artifactCache) touch(key string) {
	for index, item := range c.order {
		if item == key {
			c.order = append(c.order[:index], c.order[index+1:]...)
			break
		}
	}
	c.order = append(c.order, key)
	for len(c.order) > 32 {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
}

// Latest projections are keyed by filename, separately from JSON signatures.
// Same-name writes retain their cached projection across index TTL refreshes.
// Caller holds artifacts.mu while reading or refreshing the shared index.
func (o *Operations) artifactIndex(data *store.Store, session string) *artifactIndex {
	c := &o.artifacts
	directory := filepath.Join(data.SessionPaths(session).Dir, "artifacts")
	info, err := os.Stat(directory)
	if err != nil {
		return &artifactIndex{}
	}
	now := time.Now
	if o.CacheNow != nil {
		now = o.CacheNow
	}
	at, mtime := now().UnixMilli(), info.ModTime().UnixMilli()
	key := strings.ReplaceAll(data.WorkspaceRoot, "::", ":") + "::" + strings.ReplaceAll(session, "::", ":")
	if c.entries == nil {
		c.entries = map[string]*artifactIndex{}
	}
	index := c.entries[key]
	if index == nil || index.mtime != mtime || at-index.at > 2000 {
		entries, _ := os.ReadDir(directory)
		names, dispatch := []string{}, []string{}
		for _, entry := range entries {
			if artifactName(entry.Name(), "skill-candidate-") {
				names = append(names, entry.Name())
			}
			if artifactName(entry.Name(), "dispatch-run-") {
				dispatch = append(dispatch, entry.Name())
			}
		}
		descending(names)
		descending(dispatch)
		names = names[:min(len(names), 200)]
		dispatch = dispatch[:min(len(dispatch), 200)]
		updated := &artifactIndex{at: at, mtime: mtime, names: names, dispatchNames: dispatch}
		if len(names) > 0 {
			updated.latestName = names[0]
		}
		if len(dispatch) > 0 {
			updated.dispatchName = dispatch[0]
		}
		if index != nil {
			if index.latestName == updated.latestName {
				updated.latest = index.latest
			}
			if index.dispatchName == updated.dispatchName {
				updated.dispatch = index.dispatch
			}
		}
		index = updated
		c.entries[key] = index
	}
	c.touch(key)
	return index
}

func (o *Operations) candidateArtifacts(ctx context.Context, data *store.Store, session string, limit int) (j.Value, []j.Value, error) {
	c := &o.artifacts
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return j.Value{}, nil, err
	}
	index := o.artifactIndex(data, session)
	if len(index.names) == 0 {
		return j.Value{Kind: j.Null}, []j.Value{}, nil
	}
	read := func(name string) (j.Value, error) {
		if err := ctx.Err(); err != nil {
			return j.Value{}, err
		}
		absolute := filepath.Join(data.SessionPaths(session).Dir, "artifacts", name)
		return reporting.CandidateArtifact(data.WorkspaceRoot, absolute, safeJSON(absolute))
	}
	var err error
	if !index.latest.Truthy() {
		index.latest, err = read(index.latestName)
		if err != nil {
			return j.Value{}, nil, err
		}
	}
	recent := []j.Value{}
	for _, name := range index.names[:min(len(index.names), max(0, limit))] {
		item := index.latest
		if name != index.latestName {
			item, err = read(name)
			if err != nil {
				return j.Value{}, nil, err
			}
		}
		recent = append(recent, item)
	}
	return index.latest, recent, nil
}

func (o *Operations) dispatchArtifacts(ctx context.Context, data *store.Store, session string, limit int) (j.Value, []j.Value, map[string]j.Value, error) {
	c := &o.artifacts
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return j.Value{}, nil, nil, err
	}
	index := o.artifactIndex(data, session)
	references := []j.Value{}
	artifacts := map[string]j.Value{}
	latest := j.Value{Kind: j.Null}
	if len(index.dispatchNames) == 0 {
		return latest, references, artifacts, nil
	}
	directory := filepath.Join(data.SessionPaths(session).Dir, "artifacts")
	if !index.dispatch.Truthy() {
		absolute := filepath.Join(directory, index.dispatchName)
		index.dispatch = hud.DispatchArtifact(data.WorkspaceRoot, absolute, safeJSON(absolute))
	}
	latest = index.dispatch
	for _, name := range index.dispatchNames[:min(len(index.dispatchNames), max(0, limit))] {
		if err := ctx.Err(); err != nil {
			return j.Value{}, nil, nil, err
		}
		absolute := filepath.Join(directory, name)
		relative, _ := filepath.Rel(data.WorkspaceRoot, absolute)
		relative = strings.ReplaceAll(relative, "\\", "/")
		references = append(references, j.Obj(j.Field("artifactPath", j.Str(relative))))
		if name == index.dispatchName && object(latest.Get("raw")) {
			artifacts[relative] = latest.Get("raw")
		} else {
			artifacts[relative] = safeJSON(absolute)
		}
	}
	return latest, references, artifacts, nil
}
