package bindings

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings/dashboard"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/worktree"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
)

func (h *Host) EnsureSession(ctx context.Context, o harness.Options) (string, string, error) {
	if h.config.Profiles == nil {
		return "", "", errors.New("canonical Harness profile resolver unavailable; no client catalogue fallback")
	}
	profile, err := h.config.Profiles.HarnessOptions(ctx, o.Provider)
	if err != nil {
		return "", "", err
	}
	session := text16.TrimSpace(o.Session)
	if session == "" {
		session = profile.Agent + "-" + h.config.Clock.Now().UTC().Format("20060102T150405Z") + "-solo"
	}
	meta, err := h.Context.Data.GetSessionMeta(ctx, session)
	if err != nil && !os.IsNotExist(err) {
		return "", "", err
	}
	if meta == nil {
		goal := text16.TrimSpace(o.Objective)
		if goal == "" {
			goal = "Solo harness: " + session
		}
		_, err = h.Context.Data.CreateSession(ctx, contextdb.Record{"sessionId": session, "agent": profile.Agent, "project": filepath.Base(h.config.Workspace), "goal": goal, "tags": []string{"lane:solo-harness", "provider:" + o.Provider}})
	}
	return session, profile.Agent, err
}
func (h *Host) Store(session string) journal.Store {
	return journal.Store{SessionDir: h.Context.Data.SessionPaths(session).Dir, Session: session, WorkspaceRoot: h.config.Workspace, Now: h.config.Clock.Now}
}
func (h *Host) Readiness(ctx context.Context, o harness.Options) (bool, error) {
	if err := h.requireChecks(); err != nil {
		return false, err
	}
	return h.config.Checks.Profile(ctx, o.Provider)
}
func (h *Host) DryRun(ctx context.Context, o harness.Options, summary map[string]any) (map[string]any, error) {
	if err := h.requireChecks(); err != nil {
		return nil, err
	}
	o.Session = scheduling.Text(summary["sessionId"])
	o.Objective = scheduling.Text(summary["objective"])
	o.Provider = scheduling.Text(summary["provider"])
	if tree, ok := summary["worktree"].(map[string]any); ok {
		o.Worktree = tree["enabled"] == true
	}
	checks, err := h.config.Checks.DryRun(ctx, o)
	if err != nil {
		return nil, err
	}
	status, err := h.Store(o.Session).Status(summary)
	if err != nil {
		return nil, err
	}
	return map[string]any{"verdict": checks["verdict"], "checks": checks["results"], "nextActions": checks["nextActions"], "session": status}, nil
}
func treeMap(v worktree.View) map[string]any {
	return map[string]any{"enabled": v.Enabled, "baseRef": v.BaseRef, "path": v.Path, "workspacePath": v.WorkspacePath, "initialHead": v.InitialHead, "preserved": v.Preserved, "cleanupReason": v.CleanupReason}
}
func (h *Host) Worktree(ctx context.Context, o harness.Options, summary map[string]any) (map[string]any, error) {
	if o.Subcommand == "resume" {
		if stored, ok := summary["worktree"].(map[string]any); ok && stored["enabled"] == true {
			v := worktree.View{Enabled: true, BaseRef: scheduling.Text(stored["baseRef"]), Path: scheduling.Text(stored["path"]), WorkspacePath: scheduling.Text(stored["workspacePath"]), InitialHead: scheduling.Text(stored["initialHead"])}
			if live, ok := h.activeTrees[o.Session]; ok && live.Path == v.Path {
				v = live
			}
			if v.Path != "" {
				if _, err := h.trees.Detect(ctx, v); err != nil {
					return nil, fmt.Errorf("resume worktree unavailable: %w", err)
				}
				h.activeTrees[o.Session] = v
				return treeMap(v), nil
			}
		}
	}
	v, err := h.trees.Prepare(ctx, h.config.Workspace, worktree.Options{Enabled: o.Worktree, Session: o.Session, Objective: o.Objective, BaseRef: o.BaseRef})
	if err != nil {
		return nil, err
	}
	h.activeTrees[o.Session] = v
	return treeMap(v), nil
}
func (h *Host) FinalizeWorktree(ctx context.Context, o harness.Options, tree map[string]any, status string) (map[string]any, error) {
	v, ok := h.activeTrees[o.Session]
	if !ok {
		return nil, nil
	}
	final, err := h.trees.Finalize(ctx, h.config.Workspace, v, worktree.FinalizeOptions{Status: status, PreserveOnChange: true})
	if err != nil {
		return nil, err
	}
	h.activeTrees[o.Session] = final
	return map[string]any{"enabled": final.Enabled, "baseRef": final.BaseRef, "path": final.Path, "preserved": final.Preserved, "cleanupReason": final.CleanupReason}, nil
}
func (h *Host) Dashboard(ctx context.Context) (map[string]any, error) {
	if h.config.Dashboard == nil {
		return (dashboard.Dashboard{Data: h.Context.Data, Probes: dashboard.NativeProbes{Process: clients.NativeProcess{}, Caller: h.config.Caller}}).Dashboard(ctx)
	}
	return h.config.Dashboard.Dashboard(ctx)
}
