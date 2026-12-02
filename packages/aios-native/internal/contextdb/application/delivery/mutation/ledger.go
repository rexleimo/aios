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
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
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

func Session(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		v = "default"
	}
	if !safeSession.MatchString(v) {
		return "", fmt.Errorf("unsafe sessionId: use only letters, numbers, dot, underscore, or dash")
	}
	return v, nil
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
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var decoded any
		if err := json.Unmarshal([]byte(line), &decoded); err != nil {
			return nil, err
		}
		if decoded == nil {
			return nil, fmt.Errorf("Cannot read properties of null (reading 'path')")
		}
		row, ok := decoded.(map[string]any)
		if !ok {
			continue
		}
		p := row["path"]
		if value.Truth(p) {
			paths = append(paths, value.String(p))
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
	type ledgerRow struct {
		SchemaVersion int    `json:"schemaVersion"`
		SessionID     string `json:"sessionId"`
		Path          string `json:"path"`
		ChangeType    string `json:"changeType"`
		At            string `json:"at"`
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
			raw, err := json.Marshal(ledgerRow{SchemaVersion: 1, SessionID: session, Path: p, ChangeType: kind, At: at})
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
