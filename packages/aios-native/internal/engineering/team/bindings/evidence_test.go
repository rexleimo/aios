package bindings

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type dispatchWriteFault struct{ calls, fail int }

func (w *dispatchWriteFault) Write(file string, value any) error {
	w.calls++
	if w.calls == w.fail {
		return errors.New("synthetic artifact write failure")
	}
	return (state.FileEvidenceWriter{}).Write(file, value)
}
func evidenceReport() map[string]any {
	return map[string]any{
		"blueprint": "feature", "taskTitle": "synthetic dispatch", "contextSummary": "retained evidence",
		"workItems":    []any{map[string]any{"itemId": "work-a"}},
		"dispatchPlan": map[string]any{"jobs": []any{map[string]any{"jobId": "job-a", "launchSpec": map[string]any{"workItemRefs": []string{"work-a"}}}}},
		"dispatchRun":  map[string]any{"mode": "live", "ok": false, "executorRegistry": []string{"fixture"}, "jobRuns": []any{map[string]any{"jobId": "job-a", "status": "blocked", "attempts": 2}}, "finalOutputs": []any{}, "cost": map[string]any{"inputTokens": 2.9, "outputTokens": 3, "usd": 0.03125}},
	}
}
func readEvidenceObject(t *testing.T, file string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err = text16.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
func evidenceLines(t *testing.T, file string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var row map[string]any
		if err = text16.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

func TestDispatchEvidenceCanonicalStorageAndPartialWrites(t *testing.T) {
	for _, scenario := range []string{"normal", "first-write", "event", "checkpoint", "rewrite", "missing-session", "empty-live", "late-shape-error"} {
		t.Run(scenario, func(t *testing.T) {
			root, installation := fixture(t)
			ctx := context.Background()
			_, owner, _, err := NewExecution(root, installation, execution.LaunchContext{CWD: root, Env: os.Environ()}, io.Discard, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if err = owner.Open(); err != nil {
				t.Fatal(err)
			}
			defer owner.Close()
			// The canonical store, rather than Team path conventions, resolves the state root.
			_, err = owner.Data.CreateSession(ctx, contextdb.Record{"sessionId": "evidence-fixture", "agent": "fixture", "project": "synthetic", "goal": "dispatch evidence"})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Date(2026, 11, 28, 3, 45, 0, 123000000, time.UTC)
			port := DispatchEvidence{Data: owner.Data, Now: func() time.Time { return now }, Started: now.Add(-1234 * time.Millisecond)}
			report := evidenceReport()
			options := application.Options{Session: "evidence-fixture"}
			paths := owner.Data.SessionPaths(options.Session)
			file := filepath.Join(paths.Dir, "artifacts", "dispatch-run-20261128T034500123Z.json")
			fault := &dispatchWriteFault{}
			switch scenario {
			case "first-write":
				fault.fail = 1
				port.Writer = fault
			case "rewrite":
				fault.fail = 2
				port.Writer = fault
			case "event":
				if err = os.Remove(paths.Events); err != nil {
					t.Fatal(err)
				}
				if err = os.Mkdir(paths.Events, 0700); err != nil {
					t.Fatal(err)
				}
			case "checkpoint":
				if err = os.Remove(paths.Checkpoints); err != nil {
					t.Fatal(err)
				}
				if err = os.Mkdir(paths.Checkpoints, 0700); err != nil {
					t.Fatal(err)
				}
			case "missing-session":
				options.Session = ""
			case "empty-live":
				report["dispatchRun"].(map[string]any)["jobRuns"] = []any{}
			case "late-shape-error":
				report["dispatchRun"].(map[string]any)["jobRuns"] = []any{nil}
			}
			err = port.Persist(ctx, options, report)
			if scenario == "first-write" {
				if err == nil {
					t.Fatal("initial write failure swallowed")
				}
				if len(evidenceLines(t, paths.Events)) != 0 || len(evidenceLines(t, paths.Checkpoints)) != 0 {
					t.Fatal("effects preceded artifact")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			result, ok := report["dispatchEvidence"].(state.Evidence)
			if !ok {
				t.Fatal(report)
			}
			if scenario == "missing-session" || scenario == "empty-live" {
				if result.Persisted || result.Reason == "" {
					t.Fatal(result)
				}
				if _, err = os.Stat(file); !os.IsNotExist(err) {
					t.Fatal("ineligible call wrote artifact", err)
				}
				return
			}
			payload := readEvidenceObject(t, file)
			if scenario == "late-shape-error" {
				if result.Persisted || !strings.Contains(result.Error, "reading 'status'") || len(evidenceLines(t, paths.Events)) != 0 || len(evidenceLines(t, paths.Checkpoints)) != 0 {
					t.Fatal(result)
				}
				return
			}
			job := payload["dispatchRun"].(map[string]any)["jobRuns"].([]any)[0].(map[string]any)
			if job["turnId"] != "20261128T034500123Z:job-a:a2" || job["workItemRefs"].([]any)[0] != "work-a" {
				t.Fatal(job)
			}
			if _, exists := report["dispatchRun"].(map[string]any)["jobRuns"].([]any)[0].(map[string]any)["turnId"]; exists {
				t.Fatal("artifact enrichment mutated runtime report")
			}
			if scenario == "event" {
				if result.Persisted || result.Error == "" || len(evidenceLines(t, paths.Checkpoints)) != 0 {
					t.Fatal(result)
				}
				return
			}
			events := evidenceLines(t, paths.Events)
			if len(events) != 1 {
				t.Fatal(events)
			}
			if !strings.Contains(events[0]["text"].(string), "cost=tokens=5 usd=0.0313") {
				t.Fatal(events)
			}
			turn := events[0]["turn"].(map[string]any)
			if turn["turnType"] != "verification" || turn["outcome"] != "retry-needed" {
				t.Fatal(turn)
			}
			if scenario == "checkpoint" {
				if result.Persisted || result.Error == "" {
					t.Fatal(result)
				}
				return
			}
			checkpoints := evidenceLines(t, paths.Checkpoints)
			if len(checkpoints) != 1 {
				t.Fatal(checkpoints)
			}
			telemetry := checkpoints[0]["telemetry"].(map[string]any)
			verification := telemetry["verification"].(map[string]any)
			if !strings.Contains(verification["evidence"].(string), "event=evidence-fixture#1;") || checkpoints[0]["status"] != "blocked" || telemetry["failureCategory"] != "dispatch-runtime-blocked" || telemetry["elapsedMs"] != float64(1234) {
				t.Fatal(checkpoints)
			}
			if scenario == "rewrite" {
				if result.Persisted || result.Error == "" || payload["dispatchEvidence"] != nil {
					t.Fatal(result, payload)
				}
				return
			}
			if !result.Persisted || result.EventID != "evidence-fixture#1" || result.CheckpointID != "evidence-fixture#C1" || result.Status != "blocked" || payload["dispatchEvidence"] == nil {
				t.Fatal(result, payload)
			}
			t.Log("real ContextDB event/checkpoint/artifact agree; source failure order retained; synthetic state only")
		})
	}
}
