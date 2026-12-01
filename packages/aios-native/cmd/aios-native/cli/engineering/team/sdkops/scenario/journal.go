package scenario

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	harnessbindings "github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type journalCrashInput struct {
	FaultAfter   string `json:"faultAfter"`
	FaultBefore  string `json:"faultBefore"`
	StaleSummary bool   `json:"staleSummary"`
	Iteration    int    `json:"iteration"`
}

type recordingContext struct {
	inner        lifecycle.ContextPort
	continuity   string
	faultBefore  string
	reportEffect func(string, string) error
}

func (c recordingContext) Checkpoint(ctx context.Context, summary map[string]any, i scheduling.Iteration) (any, error) {
	value, err := c.inner.Checkpoint(ctx, summary, i)
	if err != nil {
		return value, err
	}
	if err = c.reportEffect("checkpoint", ""); err != nil {
		return nil, err
	}
	return value, nil
}

func (c recordingContext) Continuity(ctx context.Context, objective string, i scheduling.Iteration) error {
	if c.faultBefore == "continuity" {
		return errors.New("finite journal fault before continuity")
	}
	if err := c.inner.Continuity(ctx, objective, i); err != nil {
		return err
	}
	return c.reportEffect("continuity", c.continuity)
}

func journalKind(name, dir string) (string, string) {
	switch {
	case strings.HasSuffix(name, ".log.jsonl"):
		return "log", filepath.Join(dir, name)
	case name == "run-summary.json":
		return "summary", filepath.Join(dir, name)
	case strings.HasPrefix(name, "iteration-") && strings.HasSuffix(name, ".json"):
		return "iteration", filepath.Join(dir, name)
	}
	return "", ""
}

// journal drives the canonical ordered commit through lifecycle persistence.
// The fixture selects a fault point; it never reorders the commit itself.
func (b Bindings) journal(ctx context.Context, request Request, setup Setup) (any, error) {
	var in journalCrashInput
	if err := text16.Unmarshal(request.Inputs, &in); err != nil {
		return nil, err
	}
	crashFixture := in.Iteration > 0 || in.FaultAfter != "" || in.FaultBefore != "" || in.StaleSummary
	if !crashFixture {
		return fixtures.Journal(request.Inputs, setup.Workspace)
	}
	owner, err := contextstore.Open(contextstore.Config{Workspace: setup.Workspace})
	if err != nil {
		return nil, err
	}
	defer owner.Close()
	session := "synthetic-crash"
	store := journal.Store{WorkspaceRoot: setup.Workspace, Session: session, SessionDir: owner.SessionPaths(session).Dir, Now: time.Now}
	if err := os.MkdirAll(store.Dir(), 0755); err != nil {
		return nil, err
	}
	effect := func(kind, file string) error {
		fields := map[string]any{"kind": kind, "scenarioId": request.ScenarioID, "op": request.Op}
		if file != "" {
			fields["file"] = file
		}
		return observerCall(ctx, setup, "/effect", fields)
	}
	store.Before = func(name string) error {
		kind, file := journalKind(name, store.Dir())
		if kind == "" {
			return nil
		}
		if in.FaultAfter == "iteration" && kind == "log" {
			return errors.New("finite journal fault after iteration")
		}
		return effect(kind, file)
	}
	if in.StaleSummary {
		stale := map[string]any{"schemaVersion": 1, "lastIteration": 0, "updatedAt": "2026-01-01T00:00:00.000Z"}
		raw, err := text16.MarshalIndent(stale, "", "  ")
		if err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(store.Dir(), "run-summary.json"), append(raw, '\n'), 0644); err != nil {
			return nil, err
		}
	}
	record := map[string]any{"schemaVersion": 1, "sessionId": session, "outcome": "noop", "stage": "development", "summary": "finite journal crash record"}
	iteration, err := scheduling.Normalize(record, lifecycle.RealClock{}.Now())
	if err != nil {
		return nil, err
	}
	iteration.SessionID = session
	iteration.Iteration = in.Iteration
	if iteration.Iteration < 1 {
		iteration.Iteration = 1
	}
	contextPort := recordingContext{inner: harnessbindings.IterationContext{Data: owner}, continuity: owner.SessionPaths(session).ContinuityJSON, faultBefore: in.FaultBefore, reportEffect: effect}
	deps := lifecycle.Dependencies{Store: store, Context: contextPort, Clock: lifecycle.RealClock{}}
	summary := map[string]any{"objective": "finite journal crash objective", "sessionId": session}
	_, persistErr := deps.PersistIterationState(ctx, summary, iteration, lifecycle.Turn{})
	latest, latestErr := store.Latest()
	if latestErr != nil {
		return nil, latestErr
	}
	result := fixtures.JournalResult{Latest: latest, Paths: store.Paths()}
	if persistErr != nil {
		result.Record = map[string]any{"persistError": persistErr.Error()}
	}
	return result, nil
}
