package worktree

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
	"strings"
)

func (m *Manager) Prepare(ctx context.Context, root string, o Options) (View, error) {
	if o.BaseRef = text16.TrimSpace(o.BaseRef); o.BaseRef == "" {
		o.BaseRef = "HEAD"
	}
	v := View{Enabled: o.Enabled, BaseRef: o.BaseRef, Session: text16.TrimSpace(o.Session), Objective: text16.TrimSpace(o.Objective)}
	if !o.Enabled {
		return v, nil
	}
	if m.Git == nil {
		return v, errors.New("canonical git process adapter required")
	}
	if v.Session == "" {
		v.Session = "session"
	}
	workspace, err := os.MkdirTemp(m.Temp, "aios-worker-journal-"+v.Session+"-")
	if err != nil {
		return v, err
	}
	nonce := rand.Text()
	if err = os.WriteFile(filepath.Join(workspace, ".owner"), []byte(nonce), 0600); err != nil {
		return v, err
	}
	v.WorkspacePath, v.Path = workspace, filepath.Join(workspace, "repo")
	if _, err = m.Git.Run(ctx, root, "worktree", "add", "--detach", v.Path, v.BaseRef); err != nil {
		return v, err
	}
	v.InitialHead, err = m.Git.Run(ctx, v.Path, "rev-parse", "HEAD")
	if err != nil {
		return v, err
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return v, err
	}
	v.handle = &ownedTree{manager: m, root: absolute, path: v.Path, workspace: workspace, nonce: nonce}
	return v, nil
}

func (m *Manager) Detect(ctx context.Context, v View) (Changes, error) {
	if !v.Enabled || v.Path == "" {
		return Changes{}, nil
	}
	if m.Git == nil {
		return Changes{}, errors.New("canonical git process adapter required")
	}
	status, err := m.Git.Run(ctx, v.Path, "status", "--short")
	if err != nil {
		return Changes{}, err
	}
	head, err := m.Git.Run(ctx, v.Path, "rev-parse", "HEAD")
	if err != nil {
		return Changes{}, err
	}
	dirty, changed := text16.TrimSpace(status) != "", text16.TrimSpace(v.InitialHead) != "" && head != v.InitialHead
	return Changes{Changed: dirty || changed, Dirty: dirty, HeadChanged: changed, Status: status, Head: head}, nil
}

func (m *Manager) Finalize(ctx context.Context, root string, v View, o FinalizeOptions) (View, error) {
	if !v.Enabled || v.Path == "" {
		return View{BaseRef: v.BaseRef}, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	absolute, err := filepath.Abs(root)
	if err != nil {
		return v, err
	}
	h := v.handle
	// Saved summary fields cannot recreate this handle, even with forceCleanup.
	if h == nil || h.manager != m || h.removed || h.root != absolute || h.path != v.Path || h.workspace != v.WorkspacePath {
		v.Preserved = true
		v.CleanupReason = "owned-worktree-handle-unavailable"
		return v, nil
	}
	raw, err := os.ReadFile(filepath.Join(h.workspace, ".owner"))
	if err != nil || string(raw) != h.nonce {
		v.Preserved = true
		v.CleanupReason = "owned-worktree-handle-unavailable"
		return v, nil
	}
	changes, err := m.Detect(ctx, v)
	if err != nil {
		return v, err
	}
	status := strings.ToLower(text16.TrimSpace(o.Status))
	preserveStatus := status == "blocked" || status == "human-gate" || status == "stopped" || status == "failed" || status == "backoff"
	if !o.ForceCleanup && (o.PreserveOnChange && changes.Changed || preserveStatus) {
		v.Preserved = true
		v.CleanupReason = "status-" + status
		if changes.Changed {
			v.CleanupReason = "changes-detected"
		}
		return v, nil
	}
	// The shared process owner joins git before any owned sandbox directory removal.
	_, removeErr := m.Git.Run(ctx, root, "worktree", "remove", "--force", h.path)
	if removeErr != nil {
		return v, removeErr
	}
	if err = os.RemoveAll(h.workspace); err != nil {
		return v, err
	}
	h.removed = true
	v.Path, v.WorkspacePath = "", ""
	v.Preserved = false
	v.CleanupReason = "no-output"
	if o.ForceCleanup {
		v.CleanupReason = "force-cleanup"
	}
	return v, nil
}
