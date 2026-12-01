package team

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	harnessbindings "github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
	"time"
)

func persistenceSDK(ctx context.Context, relay *callbackRelay, raw json.RawMessage) (any, error) {
	var in struct {
		Root              string          `json:"rootDir"`
		Session           string          `json:"sessionId"`
		Summary           map[string]any  `json:"summary"`
		Outcome           map[string]any  `json:"outcome"`
		Prompt            string          `json:"prompt"`
		Raw               string          `json:"rawOutput"`
		Logs              json.RawMessage `json:"extraLogEntries"`
		Now               *int64          `json:"nowMs"`
		ObserveWrites     bool            `json:"observeWrites"`
		CheckpointEnabled *bool           `json:"checkpointEnabled"`
		NativeContinuity  bool            `json:"nativeContinuity"`
		NativeCheckpoint  bool            `json:"nativeCheckpoint"`
	}
	if err := text16.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	now := time.Now()
	if in.Now != nil {
		now = time.UnixMilli(*in.Now)
	}
	owner, err := contextstore.Open(contextstore.Config{Workspace: in.Root, Now: func() time.Time { return now }, IndexFactory: func(file string) (contextdb.Index, error) { return sqlite.Open(file) }})
	if err != nil {
		return nil, err
	}
	defer owner.Close()
	value, err := j.Parse(raw)
	if err != nil {
		return nil, err
	}
	extra := value.Get("extraLogEntries")
	invalidExtra := extra.Kind != j.Undefined && extra.Kind != j.Array && extra.Kind != j.String
	var logs []any
	if extra.Kind == j.Array {
		if err = text16.Unmarshal(in.Logs, &logs); err != nil {
			return nil, err
		}
	}
	outcome, err := scheduling.Normalize(in.Outcome, now)
	if err != nil {
		return nil, err
	}
	session := text16.TrimSpace(in.Session)
	store := journal.Store{WorkspaceRoot: in.Root, Session: session, SessionDir: owner.SessionPaths(session).Dir, Now: func() time.Time { return now }}
	port := &callbackHarness{relay: relay}
	if in.ObserveWrites || invalidExtra {
		store.Before = func(name string) error {
			if invalidExtra {
				return fmt.Errorf("extraLogEntries is not iterable")
			}
			return port.call(ctx, "before-write", map[string]any{"operation": name}, nil)
		}
	}
	contextPort := persistenceContext{port: port, checkpoint: in.CheckpointEnabled == nil || *in.CheckpointEnabled, session: session, nativeCheckpoint: in.NativeCheckpoint, nativeContinuity: in.NativeContinuity}
	if in.NativeContinuity || in.NativeCheckpoint {
		contextPort.native = &harnessbindings.IterationContext{Data: owner}
	}
	deps := lifecycle.Dependencies{Store: store, Context: contextPort, Clock: lifecycle.RealClock{}}
	result, err := deps.PersistIterationState(ctx, in.Summary, outcome, lifecycle.Turn{Prompt: in.Prompt, Raw: in.Raw, Logs: logs})
	if err == nil {
		result["summaryPath"] = store.Paths()["summaryPath"]
	}
	return result, err
}

type persistenceContext struct {
	port                               *callbackHarness
	checkpoint                         bool
	session                            string
	native                             *harnessbindings.IterationContext
	nativeCheckpoint, nativeContinuity bool
}

func (p persistenceContext) Checkpoint(ctx context.Context, summary map[string]any, i scheduling.Iteration) (any, error) {
	if !p.checkpoint {
		return map[string]any{"persisted": false, "reason": "checkpoint-writer-disabled"}, nil
	}
	if p.nativeCheckpoint {
		i.SessionID = p.session
		return p.native.Checkpoint(ctx, summary, i)
	}
	return p.port.Checkpoint(ctx, summary, i)
}
func (p persistenceContext) Continuity(ctx context.Context, objective string, i scheduling.Iteration) error {
	if p.nativeContinuity {
		i.SessionID = p.session
		return p.native.Continuity(ctx, objective, i)
	}
	return p.port.Continuity(ctx, objective, i)
}

func journalSDK(raw json.RawMessage) (any, bool, error) {
	var in struct {
		Action     string         `json:"action"`
		Root       string         `json:"rootDir"`
		SessionDir string         `json:"sessionDir"`
		Summary    map[string]any `json:"summary"`
		Record     map[string]any `json:"record"`
		Logs       []any          `json:"logs"`
		Stop       bool           `json:"stopRequested"`
		Reason     string         `json:"reason"`
		Now        *int64         `json:"nowMs"`
	}
	if err := text16.Unmarshal(raw, &in); err != nil {
		return nil, true, err
	}
	value, err := j.Parse(raw)
	if err != nil {
		return nil, true, err
	}
	session := ""
	if v := value.Get("sessionId"); !v.Nullish() {
		session = text16.TrimSpace(v.JSString())
	}
	if in.Root == "" {
		in.Root, _ = os.Getwd()
	}
	if in.SessionDir == "" {
		owner, err := contextstore.Open(contextstore.Config{Workspace: in.Root})
		if err != nil {
			return nil, true, err
		}
		in.SessionDir = owner.SessionPaths(session).Dir
	}
	store := journal.Store{SessionDir: in.SessionDir, Session: session, WorkspaceRoot: in.Root}
	now := time.Now()
	if in.Now != nil {
		now = time.UnixMilli(*in.Now)
		store.Now = func() time.Time { return now }
	}
	record := in.Record
	if record == nil {
		record = in.Summary
	}
	if record == nil {
		record = map[string]any{}
	}
	copyRecord := map[string]any{}
	for key, value := range record {
		copyRecord[key] = value
	}
	record = copyRecord
	record["sessionId"] = session
	switch in.Action {
	case "session-dir":
		return store.SessionDir, true, nil
	case "journal-dir":
		return filepath.Join(store.SessionDir, "artifacts", "worker-journal"), true, nil
	case "paths":
		return store.Paths(), true, nil
	case "init":
		out, err := store.Init(record)
		return out, true, err
	case "summary":
		if session == "" {
			return nil, true, nil
		}
		out, err := store.Summary()
		return out, true, err
	case "write-summary":
		out, err := store.WriteSummary(record)
		if err != nil {
			return nil, true, err
		}
		out["summaryPath"] = store.Paths()["summaryPath"]
		return out, true, nil
	case "append":
		v := value.Get("record")
		if v.Nullish() {
			v = value.Get("summary")
		}
		v.Set("sessionId", j.Str(session))
		if n := value.Get("iteration"); n.Kind != j.Undefined {
			v.Set("iteration", n)
		}
		out, err := store.AppendSource(v, in.Logs)
		return out, true, err
	case "latest":
		out, err := store.Latest()
		return out, true, err
	case "read-control":
		out, err := store.ReadControl()
		return out, true, err
	case "write-control":
		out, err := store.WriteControl(record)
		return out, true, err
	case "control":
		out, err := store.Control(in.Stop, in.Reason)
		if err == nil {
			out["controlPath"] = store.Paths()["controlPath"]
		}
		return out, true, err
	case "request-stop", "clear-stop":
		reason := in.Reason
		if in.Action == "request-stop" {
			if value.Get("reason").Kind == j.Undefined {
				reason = "operator-request"
			}
		} else {
			reason = ""
		}
		out, err := store.Control(in.Action == "request-stop", reason)
		if err == nil {
			out["controlPath"] = store.Paths()["controlPath"]
		}
		return out, true, err
	case "status":
		summary, err := store.Summary()
		if err != nil {
			return nil, true, err
		}
		out, err := store.Status(summary)
		return out, true, err
	case "consistency":
		summary := in.Summary
		if summary == nil {
			summary, err = store.Summary()
			if err != nil {
				return nil, true, err
			}
		}
		out, err := store.Consistency(summary)
		return out, true, err
	default:
		return nil, true, fmt.Errorf("unsupported journal operation: %s", in.Action)
	}
}
