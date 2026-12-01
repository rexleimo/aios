package orchestration_test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/clarity"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestPublicSimulationPersistsClarityBeforeDispatchThroughCanonicalStores(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "learning-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct{ Cases []struct{ Name, Root string } }
	if err = json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	seed := ""
	for _, row := range fixtures.Cases {
		if row.Name == "auth-retries-cost" {
			seed = row.Root
		}
	}
	if seed == "" {
		t.Fatal("real ContextDB source fixture required")
	}
	root := t.TempDir()
	copyFixture(t, seed, root)
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	t.Setenv("AIOS_EXECUTE_LIVE", "1")
	t.Setenv("AIOS_SUBAGENT_SIMULATE", "1")
	t.Setenv("AIOS_ENTROPY_AUTO", "0")
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{CWD: root, InstallRoot: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Env: os.Environ()}, Output: io.Discard, Error: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	result, err := app.Team.Orchestrate(context.Background(), application.Options{Session: "synthetic", Dispatch: "local", Mode: "live", Force: true, Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 {
		t.Fatal(result)
	}
	encoded, err := text16.Marshal(result.Report)
	if err != nil {
		t.Fatal(err)
	}
	report, err := j.Parse(encoded)
	if err != nil {
		t.Fatal(err)
	}
	gate := report.Get("clarityGate")
	if !gate.Get("needsHuman").Bool || !gate.Get("evidence").Get("persisted").Bool || !report.Get("dispatchEvidence").Get("persisted").Bool {
		t.Fatal("actual canonical evidence not persisted", string(encoded))
	}
	events, err := app.Context.Data.ReadSessionEvents(context.Background(), "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	human, dispatch := -1, -1
	for n, event := range events {
		if event["kind"] == "orchestration.human-gate" {
			human = n
			raw, err := text16.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			value, err := j.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !regexp.MustCompile(`^clarity:\d{8}T\d{9}Z:summary$`).MatchString(value.Get("turn").Get("turnId").Text) {
				t.Fatal("source turn stamp changed", event)
			}
		}
		if event["kind"] == "orchestration.dispatch-run" {
			dispatch = n
		}
	}
	if human < 0 || dispatch <= human {
		t.Fatal("source partial-write ordering changed", events)
	}
	learn, err := learning.Build(context.Background(), app.Context.Data, "synthetic", 10, time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	cleared := clarity.Evaluate("synthetic", learn, j.Obj(), map[string]string{})
	if cleared.Get("metrics").Get("blockedCheckpointsExcluded").Num != 1 {
		t.Fatal("clarity checkpoint feeds its own blocking threshold", cleared)
	}
	if _, err = os.Stat(filepath.Join(root, ".aios/planning/active.json")); !os.IsNotExist(err) {
		t.Fatal("evidence persistence activated a workflow", err)
	}
}
