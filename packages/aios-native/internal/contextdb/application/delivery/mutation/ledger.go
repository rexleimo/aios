package mutation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type ChangedFile struct {
	Path       string `json:"path"`
	ChangeType string `json:"changeType"`
}
type Observation struct {
	SchemaVersion    int           `json:"schemaVersion"`
	Kind             string        `json:"kind"`
	Available        bool          `json:"available"`
	Files            []ChangedFile `json:"files"`
	SnapshotStrategy string        `json:"snapshotStrategy"`
	Reason           string        `json:"reason,omitempty"`
}

var safeSession = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func Session(value string) (string, error) {
	value = text16.TrimSpace(value)
	if value == "" {
		value = "default"
	}
	if !safeSession.MatchString(value) {
		return "", fmt.Errorf("unsafe sessionId: use only letters, numbers, dot, underscore, or dash")
	}
	return value, nil
}
func ledger(state, session string) string {
	return filepath.Join(state, "sessions", session, "changed-files.jsonl")
}
func ReadLedger(ctx context.Context, state, session, library string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := files.ReadRequired(ledger(state, session))
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, line := range strings.Split(raw, "\n") {
		line = text16.TrimSpace(line)
		if line == "" {
			continue
		}
		var decoded any
		if err := text16.Unmarshal([]byte(line), &decoded); err != nil {
			var syntax *json.SyntaxError
			if errors.As(err, &syntax) {
				return nil, &text16.ValueError{Name: "SyntaxError", Message: value.JSONError([]byte(line), err)}
			}
			return nil, err
		}
		row, err := j.Parse([]byte(line))
		if err != nil {
			return nil, err
		}
		if row.Kind == j.Null {
			return nil, &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of null (reading 'path')"}
		}
		value := row.Get("path")
		if value.Truthy() {
			paths = append(paths, value.JSString())
		}
	}
	return Unique(paths, library)
}
func Finish(ctx context.Context, cfg Config, session, at string, before Snapshot, persist bool) (Observation, error) {
	var after Snapshot
	var err error
	if before.Strategy == "scoped_roots" {
		ignored, e := Ignored(ctx, cfg.Root, cfg.Library)
		if e != nil {
			return Observation{}, e
		}
		if ignored.Available {
			after, err = Capture(ctx, cfg, ignored.Roots, true)
		} else {
			after = Snapshot{Available: false, Error: "git ignored-root observation unavailable after dispatch"}
		}
	} else {
		after, err = Capture(ctx, cfg, nil, false)
	}
	if err != nil {
		return Observation{}, err
	}
	out := Observation{SchemaVersion: 1, Kind: "session.workspace-mutation-observation", Available: before.Available && after.Available, Files: []ChangedFile{}, SnapshotStrategy: before.Strategy}
	if before.Strategy != after.Strategy {
		out.SnapshotStrategy = "mixed"
	}
	if !out.Available {
		out.Reason = before.Error
		if out.Reason == "" {
			out.Reason = after.Error
		}
		if out.Reason == "" {
			out.Reason = "workspace_snapshot_unavailable"
		}
		return out, nil
	}
	paths := []string{}
	seen := map[string]bool{}
	for p := range before.Entries {
		seen[p] = true
		paths = append(paths, p)
	}
	for p := range after.Entries {
		if !seen[p] {
			paths = append(paths, p)
		}
	}
	paths, err = Sort(paths, cfg.Library)
	if err != nil {
		return out, err
	}
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		old, was := before.Entries[p]
		next, is := after.Entries[p]
		if was == is && old == next {
			continue
		}
		kind := "modified"
		if !was {
			kind = "created"
		} else if !is {
			kind = "deleted"
		}
		if persist {
			row := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("sessionId", j.Str(session)), j.Field("path", j.Str(p)), j.Field("changeType", j.Str(kind)), j.Field("at", j.Str(at)))
			raw, err := j.Stringify(row, 0)
			if err != nil {
				return out, err
			}
			if err := files.AppendText(ledger(cfg.StateRoot, session), string(raw)+"\n"); err != nil {
				return out, err
			}
		}
		out.Files = append(out.Files, ChangedFile{p, kind})
	}
	return out, nil
}
