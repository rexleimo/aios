// Package lifecycle connects the managed turn to canonical ContextDB operations.
package lifecycle

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
)

type Context struct {
	Workspace string
	CallerCWD string
	Env       map[string]string
	Data      *store.Store
	mu        sync.Mutex
}

func (c *Context) Open() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Data != nil {
		return nil
	}
	data, err := store.Open(store.Config{Workspace: c.Workspace, Env: c.Env, IndexFactory: func(file string) (contextdb.Index, error) { return sqlite.Open(file) }})
	if err != nil {
		return err
	}
	c.Data = data
	return nil
}
func (c *Context) Init(ctx context.Context, o turn.Options) error {
	if err := c.Open(); err != nil {
		return err
	}
	_, err := c.Data.Ensure(ctx)
	return err
}
func (c *Context) Session(ctx context.Context, o turn.Options) (string, error) {
	if o.Session != "" {
		return o.Session, nil
	}
	row, err := c.Data.FindLatestSession(ctx, o.Agent, o.Project)
	if err != nil {
		return "", err
	}
	if row != nil {
		if id, ok := row["sessionId"].(string); ok && id != "" {
			return id, nil
		}
	}
	goal := o.Goal
	if goal == "" {
		goal = "Shared context session for " + o.Agent + " on " + o.Project
	}
	row, err = c.Data.CreateSession(ctx, contextdb.Record{"agent": o.Agent, "project": o.Project, "goal": goal, "tags": []string{}})
	if err != nil {
		return "", err
	}
	id, _ := row["sessionId"].(string)
	return id, nil
}
func (c *Context) WorkspaceIndex(ctx context.Context, o turn.Options) error {
	created, err := c.Data.InitializeWorkspace(ctx)
	if err != nil {
		return err
	}
	if created {
		_, err = c.Data.RebuildSkillIndex(ctx)
	}
	return err
}
func (c *Context) Event(ctx context.Context, event turn.Event) error {
	hindsight := "pending"
	if event.Role == "assistant" {
		hindsight = "evaluated"
	}
	meta := contextdb.Record{"turnId": event.TurnID, "turnType": "main", "environment": "cli", "hindsightStatus": hindsight}
	if event.ParentID != "" {
		meta["parentTurnId"] = event.ParentID
	}
	if event.Outcome != "" {
		meta["outcome"] = event.Outcome
	}
	_, err := c.Data.AppendEvent(ctx, contextdb.Record{"sessionId": event.Session, "role": event.Role, "kind": event.Kind, "text": event.Text, "refs": []string{}, "turn": meta})
	return err
}
func (c *Context) Checkpoint(ctx context.Context, in turn.Checkpoint) error {
	telemetry := contextdb.Record{"verification": contextdb.Record{"result": "unknown"}, "retryCount": 0, "cost": contextdb.Record{}}
	if in.Elapsed != 0 {
		telemetry["elapsedMs"] = float64(in.Elapsed.Milliseconds())
	}
	if in.Category != "" {
		telemetry["failureCategory"] = in.Category
	}
	_, err := c.Data.WriteCheckpoint(ctx, contextdb.Record{"sessionId": in.Session, "summary": in.Summary, "status": in.Status, "nextActions": strings.Split(in.Next, "|"), "artifacts": []string{}, "telemetry": telemetry})
	return err
}
func (c *Context) Continuity(ctx context.Context, in turn.Continuity) error {
	return c.Data.WriteContinuity(ctx, in.Session, contextdb.Record{"intent": in.Intent, "summary": in.Summary, "touchedFiles": store.TouchedFiles(c.Workspace, c.CallerCWD, in.Prompt, in.Output), "nextActions": strings.Split(in.Next, "|")})
}
func (c *Context) Handoff(ctx context.Context, in turn.Continuity) error {
	confidence := "high"
	if in.ExitCode != 0 {
		confidence = "low"
	}
	row := contextdb.Record{"fromAgent": contextdb.Record{"sessionId": in.Session, "agentType": in.Agent, "role": "implementer"}, "intent": in.Intent, "progress": in.Summary, "nextActions": strings.Split(in.Next, "|"), "blockers": []string{}, "touchedFiles": store.TouchedFiles(c.Workspace, c.CallerCWD, in.Prompt, in.Output), "workspaceChanges": []contextdb.Record{}, "pendingWrites": []string{}, "confidence": confidence, "assumptions": []string{}}
	return c.Data.WriteHandoff(ctx, in.Session, row)
}
func (c *Context) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Data == nil {
		return nil
	}
	err := c.Data.Close()
	c.Data = nil
	return err
}
func (c *Context) WorkspaceCommand(ctx context.Context, command string) (any, error) {
	if err := c.Open(); err != nil {
		return nil, err
	}
	switch command {
	case "workspace-init":
		created, err := c.Data.InitializeWorkspace(ctx)
		if err != nil {
			return nil, err
		}
		count, err := c.Data.RebuildSkillIndex(ctx)
		meta, metaErr := c.Data.WorkspaceMeta()
		if err == nil {
			err = metaErr
		}
		return map[string]any{"created": created, "meta": meta, "skillCount": count}, err
	case "workspace-sync":
		count, err := c.Data.RebuildSkillIndex(ctx)
		return map[string]any{"synced": count}, err
	}
	return nil, fmt.Errorf("workspace command owner unavailable: %s", command)
}
