package state

import (
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Target struct {
	Path    string `json:"path"`
	Existed bool   `json:"existed"`
	Type    string `json:"type"`
}
type Snapshot struct {
	Schema  int      `json:"schemaVersion"`
	Kind    string   `json:"kind"`
	Created string   `json:"createdAt"`
	Session string   `json:"sessionId"`
	Job     string   `json:"jobId"`
	Phase   string   `json:"phaseId"`
	Role    string   `json:"role"`
	Targets []Target `json:"targets"`
	Backup  string   `json:"backupPath"`
	Hint    string   `json:"restoreHint"`
	History []any    `json:"rollbackHistory,omitempty"`
}

func relative(raw string) string {
	p := dag.NormalizePath(raw)
	if p == "" || p == "." || strings.HasPrefix(p, "../") || p == ".." || strings.Contains(p, "/../") {
		return ""
	}
	return p
}
func copyTarget(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return err
		}
		return os.Symlink(target, to)
	}
	if info.IsDir() {
		if err = os.MkdirAll(to, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err = copyTarget(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if err = os.MkdirAll(filepath.Dir(to), 0755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
func CreateSnapshot(root, session string, j dag.Job, phase dag.Phase, now time.Time) (string, *Snapshot, error) {
	session = text16.TrimSpace(session)
	prefixes := dag.OwnedPrefixes(phase, j)
	targets := []string{}
	seen := map[string]bool{}
	for _, p := range prefixes {
		p = relative(p)
		if p != "" && !seen[p] {
			targets = append(targets, p)
			seen[p] = true
		}
	}
	if len(targets) == 0 {
		return "", nil, nil
	}
	stamp := now.UTC().Format("20060102T150405Z")
	slug := regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(text16.RootLower(text16.TrimSpace(j.ID)), "_")
	if len(slug) > 120 {
		slug = slug[:120]
	}
	if slug == "" {
		slug = "job"
	}
	name := "pre-mutation-" + stamp + "-" + slug
	dir := filepath.Join(".aios", "subagent-snapshots", name)
	if session != "" {
		dir = filepath.Join(".aios", "context-db", "sessions", session, "artifacts", name)
	}
	manifest := filepath.ToSlash(filepath.Join(dir, "manifest.json"))
	backup := filepath.ToSlash(filepath.Join(dir, "backup"))
	if err := os.MkdirAll(filepath.Join(root, backup), 0755); err != nil {
		return "", nil, err
	}
	role := text16.TrimSpace(j.Role)
	if role == "" {
		role = text16.TrimSpace(phase.Role)
	}
	snapshot := &Snapshot{1, "orchestration.pre-mutation-snapshot", now.UTC().Format("2006-01-02T15:04:05.000Z"), session, text16.TrimSpace(j.ID), text16.TrimSpace(phase.ID), role, []Target{}, backup, "Restore manually from " + backup + " using " + manifest + " target metadata.", nil}
	for _, p := range targets {
		info, err := os.Lstat(filepath.Join(root, p))
		if os.IsNotExist(err) {
			snapshot.Targets = append(snapshot.Targets, Target{p, false, "missing"})
			continue
		}
		if err != nil {
			return "", nil, err
		}
		kind := "file"
		if info.IsDir() {
			kind = "dir"
		}
		snapshot.Targets = append(snapshot.Targets, Target{p, true, kind})
		if err = copyTarget(filepath.Join(root, p), filepath.Join(root, backup, p)); err != nil {
			return "", nil, err
		}
	}
	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return "", nil, err
	}
	err = os.WriteFile(filepath.Join(root, manifest), append(raw, '\n'), 0644)
	return manifest, snapshot, err
}

type RestoreEntry struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Type   string `json:"type"`
}

func Restore(root, manifest string, dryRun bool, now time.Time) ([]RestoreEntry, error) {
	file := manifest
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var snapshot Snapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		return nil, err
	}
	entries := []RestoreEntry{}
	// All restore backups are validated before the first mutation, as source.
	if !dryRun {
		for _, target := range snapshot.Targets {
			if !target.Existed {
				continue
			}
			info, err := os.Lstat(filepath.Join(root, snapshot.Backup, target.Path))
			if os.IsNotExist(err) {
				return nil, fmt.Errorf("Snapshot backup is missing: %s", target.Path)
			}
			if err != nil {
				return nil, err
			}
			if (target.Type == "dir") != info.IsDir() {
				return nil, fmt.Errorf("Snapshot backup type mismatch: %s", target.Path)
			}
		}
	}
	restored, removed := 0, 0
	for _, target := range snapshot.Targets {
		p := relative(target.Path)
		if p == "" {
			continue
		}
		action := "remove"
		if target.Existed {
			action = "restore"
			restored++
		} else {
			removed++
		}
		if !dryRun {
			if err = os.RemoveAll(filepath.Join(root, p)); err != nil {
				return entries, err
			}
			if target.Existed {
				if err = copyTarget(filepath.Join(root, snapshot.Backup, p), filepath.Join(root, p)); err != nil {
					return entries, err
				}
			}
		}
		kind := "file"
		if target.Type == "dir" {
			kind = "dir"
		}
		entries = append(entries, RestoreEntry{p, action, kind})
	}
	if !dryRun {
		var original map[string]any
		_ = json.Unmarshal(raw, &original)
		history, _ := original["rollbackHistory"].([]any)
		original["rollbackHistory"] = append(history, map[string]any{"rolledBackAt": now.UTC().Format("2006-01-02T15:04:05.000Z"), "mode": "apply", "summary": map[string]int{"total": len(entries), "restored": restored, "removed": removed}})
		raw, err = json.MarshalIndent(original, "", "  ")
		if err != nil {
			return entries, err
		}
		if err = os.WriteFile(file, append(raw, '\n'), 0644); err != nil {
			return entries, err
		}
	}
	return entries, nil
}
