package orchestration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type fixtureActions struct{}
type sourceClientView struct {
	ProviderClients map[string]string
	Commands        map[string]struct {
		UnattendedArgs   []string
		InsertAfterToken string
	}
}

func (f sourceClientView) Presentation(_ context.Context, provider, command string) (routing.ClientView, error) {
	row := f.Commands[command]
	return routing.ClientView{Client: f.ProviderClients[provider], Unattended: row.UnattendedArgs, InsertAfter: row.InsertAfterToken}, nil
}

func (fixtureActions) Execute(_ context.Context, action orchestration.Action, _ application.Options) (orchestration.ActionResult, error) {
	runner := ""
	for _, name := range []string{"quality-gate", "doctor", "release-status"} {
		if strings.HasPrefix(action.Command, "aios "+name) {
			runner = name
			break
		}
	}
	if runner == "" {
		return orchestration.ActionResult{Type: action.Type, SourceID: action.SourceID, Command: action.Command, Status: "skipped", Runner: "unsupported", Summary: "unsupported orchestrate action"}, nil
	}
	zero := 0
	summary := "fixture " + runner + " completed"
	if runner == "release-status" {
		summary = "release-status healthy samples=3"
	}
	return orchestration.ActionResult{Type: action.Type, SourceID: action.SourceID, Command: action.Command, Status: "passed", Runner: runner, Summary: summary, ExitCode: &zero}, nil
}

func differences(path string, got, want any, out *[]string) {
	if reflect.DeepEqual(got, want) || len(*out) >= 24 {
		return
	}
	g, gm := got.(map[string]any)
	w, wm := want.(map[string]any)
	if gm && wm {
		keys := []string{}
		for key := range g {
			keys = append(keys, key)
		}
		for key := range w {
			if _, ok := g[key]; !ok {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			gv, gok := g[key]
			wv, wok := w[key]
			if !gok || !wok {
				*out = append(*out, fmt.Sprintf("%s.%s presence native=%v source=%v", path, key, gok, wok))
				continue
			}
			differences(path+"."+key, gv, wv, out)
		}
		return
	}
	ga, gaok := got.([]any)
	wa, waok := want.([]any)
	if gaok && waok && len(ga) == len(wa) {
		for n := range ga {
			differences(fmt.Sprintf("%s[%d]", path, n), ga[n], wa[n], out)
		}
		return
	}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(want)
	*out = append(*out, fmt.Sprintf("%s native=%s source=%s", path, gb, wb))
}

func promotableSessionSeed() sessionSeed {
	const ts = "2026-11-28T00:00:00.000Z"
	return sessionSeed{
		Meta: `{"schemaVersion":1,"sessionId":"synthetic","agent":"claude-code","project":"aios","goal":"Ship stable feature","status":"active","createdAt":"` + ts + `","updatedAt":"` + ts + `"}`,
		Checkpoints: "" +
			`{"seq":1,"ts":"` + ts + `","status":"done","telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":1000}}` + "\n" +
			`{"seq":2,"ts":"` + ts + `","status":"done","telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":1000}}` + "\n" +
			`{"seq":3,"ts":"` + ts + `","status":"done","telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":1000}}` + "\n",
	}
}

func TestDefaultPreparationAgainstOriginalPublicOrchestrate(t *testing.T) {
	clients := defaultModelClients()
	readyPlan := "# Ready Plan\n\n## Progress\n- Step 1\n\n## Decision Log\n- Approved\n\n## Acceptance\n- Tests pass\n\n## Next Actions\n- Execute\n"

	cases := []struct {
		name          string
		seed          *sessionSeed
		extraFiles    map[string]string
		agent         string
		provider      string
		teamSupported bool
		runtimeEnv    map[string]string
		options       application.Options
		wantErr       string
		wantExit      int
		exactReport   string
		check         func(t *testing.T, report map[string]any)
	}{
		{
			name: "default-dry-run-feature",
			options: application.Options{
				Blueprint: "feature",
				Task:      "Implement widget",
				Dispatch:  "local",
				Mode:      "dry-run",
				Format:    "json",
			},
			wantExit: 0,
			check: func(t *testing.T, r map[string]any) {
				if r["blueprint"] != "feature" || r["taskTitle"] != "Implement widget" {
					t.Fatalf("unexpected header: blueprint=%v task=%v", r["blueprint"], r["taskTitle"])
				}
				plan := r["dispatchPlan"].(map[string]any)
				jobs := plan["jobs"].([]any)
				if len(jobs) != 5 {
					t.Fatalf("expected 5 jobs (4 phases + merge gate), got %d", len(jobs))
				}
				for _, rawJob := range jobs {
					job := rawJob.(map[string]any)
					if job["jobType"] == "phase" {
						launch := job["launchSpec"].(map[string]any)
						mr, ok := launch["modelRouting"].(map[string]any)
						if !ok || mr["modelId"] == "" || mr["clientId"] == "" {
							t.Fatalf("missing modelRouting on phase job %v: %v", job["jobId"], launch)
						}
					}
				}
				run := r["dispatchRun"].(map[string]any)
				if run["ok"] != true {
					t.Fatalf("expected dry-run ok=true, got %v", run)
				}
			},
		},
		{
			name: "live-capability-guard-json",
			options: application.Options{
				Blueprint: "feature",
				Task:      "Guarded task",
				Dispatch:  "local",
				Mode:      "live",
				Format:    "json",
			},
			wantExit: 1,
			exactReport: `{
				"schemaVersion":1,"generatedAt":"<clock>","kind":"guardrail.capability-unknown",
				"sessionId":null,"executionMode":"live","runtimeId":"subagent-runtime",
				"summary":{"read":"yes","write":"yes","network":"unknown","browser":"unknown","sideEffect":"yes"},
				"unknownCapabilities":["network","browser"],
				"unknownExecutors":[{"id":"local-phase","jobCount":4,"unknown":["network","browser"]}],
				"message":"[guard] refusing live execution: capability manifest has unknown surfaces (network, browser). Run dry-run first, then override with --force (or AIOS_ALLOW_UNKNOWN_CAPABILITIES=1) when you accept the risk.",
				"suggestedCommands":[
					"aios orchestrate feature --task \"Guarded task\" --dispatch local --execute dry-run --format json",
					"aios orchestrate feature --task \"Guarded task\" --force --dispatch local --execute live --format json"
				]
			}`,
		},
		{
			name:     "live-disabled-without-opt-in",
			options:  application.Options{Blueprint: "feature", Task: "Live without opt-in", Dispatch: "local", Mode: "live", Force: true, Format: "json"},
			wantExit: 0,
			check: func(t *testing.T, r map[string]any) {
				run := r["dispatchRun"].(map[string]any)
				if run["ok"] != false || run["error"] != "Live execution is disabled by default. Set AIOS_EXECUTE_LIVE=1 to opt in." {
					t.Fatalf("unexpected live-disabled dispatchRun: %v", run)
				}
			},
		},
		{
			name: "session-overlay-promote-and-context", seed: ptrSeed(promotableSessionSeed()), agent: "claude-code", provider: "claude", teamSupported: true,
			options:  application.Options{Session: "synthetic", Dispatch: "local", Mode: "dry-run", Format: "json"},
			wantExit: 0,
			check: func(t *testing.T, r map[string]any) {
				overlay := r["learnEvalOverlay"].(map[string]any)
				if overlay["selectedRecommendationId"] != "blueprint.feature" {
					t.Fatalf("expected blueprint.feature overlay, got %v", overlay)
				}
				if r["blueprint"] != "feature" || r["taskTitle"] != "Ship stable feature" {
					t.Fatalf("overlay did not apply blueprint/task: %v / %v", r["blueprint"], r["taskTitle"])
				}
				if ctxSummary, _ := r["contextSummary"].(string); !strings.Contains(ctxSummary, "learn-eval overlay: session=synthetic; selected=blueprint.feature;") {
					t.Fatalf("unexpected contextSummary: %q", ctxSummary)
				}
			},
		},
		{
			name: "unknown-recommendation-error", seed: ptrSeed(promotableSessionSeed()), agent: "claude-code", provider: "claude", teamSupported: true,
			options: application.Options{Session: "synthetic", Recommendation: "does-not-exist", Dispatch: "local", Mode: "dry-run", Format: "json"},
			wantErr: "Unknown learn-eval recommendation: does-not-exist",
		},
		{
			name: "retry-missing-artifact-error", seed: ptrSeed(authRetriesCostSessionSeed()), agent: "codex", provider: "codex", teamSupported: true,
			options: application.Options{Session: "synthetic", Retry: true, Dispatch: "local", Mode: "dry-run", Format: "json"},
			wantErr: "No blocked dispatch artifact found for session: synthetic",
		},
		{
			name: "retry-requires-local-dispatch-error", seed: ptrSeed(retryBlockedSessionSeed()), agent: "claude-code", provider: "claude", teamSupported: true,
			options: application.Options{Session: "synthetic", Retry: true, Dispatch: "none", Mode: "none", Format: "json"},
			wantErr: "--retry-blocked requires --dispatch local",
		},
		{
			name: "retry-real-artifact-dry-run", seed: ptrSeed(retryBlockedSessionSeed()), agent: "claude-code", provider: "claude", teamSupported: true,
			options:  application.Options{Session: "synthetic", Retry: true, Dispatch: "local", Mode: "dry-run", Format: "json"},
			wantExit: 0,
			check: func(t *testing.T, r map[string]any) {
				replay := r["retryReplay"].(map[string]any)
				if replay["enabled"] != true || replay["sessionId"] != "synthetic" {
					t.Fatalf("unexpected retryReplay: %v", replay)
				}
				diffs := []string{}
				differences("blockedJobIds", replay["blockedJobIds"], []any{"phase.review"}, &diffs)
				differences("seedJobIds", replay["seedJobIds"], []any{"phase.plan"}, &diffs)
				if len(diffs) > 0 {
					t.Fatal(strings.Join(diffs, "\n"))
				}
				if r["dispatchRun"].(map[string]any)["ok"] != true {
					t.Fatalf("expected retry dry-run ok=true")
				}
			},
		},
		{
			name: "preflight-auto-actions-and-readiness", seed: ptrSeed(authRetriesCostSessionSeed()), extraFiles: map[string]string{"docs/plans/ready.md": readyPlan}, agent: "codex", provider: "codex", teamSupported: true,
			options:  application.Options{Session: "synthetic", Preflight: "auto", PlanPath: "docs/plans/ready.md", Dispatch: "local", Mode: "dry-run", Format: "json"},
			wantExit: 0,
			check: func(t *testing.T, r map[string]any) {
				if readiness := r["readiness"].(map[string]any); readiness["verdict"] != "ready" {
					t.Fatalf("expected readiness verdict=ready, got %v", readiness)
				}
				results := r["dispatchPreflight"].(map[string]any)["results"].([]any)
				if len(results) == 0 || results[0].(map[string]any)["status"] != "passed" {
					t.Fatalf("expected preflight action passed, got %v", results)
				}
			},
		},
		{
			name:          "retry-blocked-unstable-hindsight-json",
			seed:          ptrSeed(unstableHindsightSessionSeed()),
			agent:         "claude-code",
			provider:      "claude",
			teamSupported: true,
			runtimeEnv: map[string]string{
				"AIOS_SUBAGENT_CLIENT":      "claude-code",
				"AIOS_SUBAGENT_CONCURRENCY": "4",
			},
			options: application.Options{
				Session:  "synthetic",
				Resume:   "synthetic",
				Retry:    true,
				Dispatch: "local",
				Mode:     "live",
				Format:   "json",
			},
			wantExit: 1,
			exactReport: `{
				"schemaVersion":1,"generatedAt":"<clock>","kind":"guardrail.retry-blocked",
				"sessionId":"synthetic","executionMode":"live","retryBlocked":true,"force":false,
				"dispatchHindsight":{"pairsAnalyzed":1,"repeatedBlockedTurns":1,"regressions":1},
				"message":"[guard] refusing live --retry-blocked for session synthetic: dispatch hindsight pairs=1 repeatBlocked=1 regressions=1. Run: aios learn-eval --session synthetic (or retry with --dry-run / --force)",
				"suggestedCommands":[
					"aios learn-eval --session synthetic",
					"aios orchestrate --session synthetic --dispatch local --execute dry-run --format json",
					"aios team --resume synthetic --retry-blocked --provider claude --workers 4 --dry-run",
					"aios hud --session synthetic --preset full"
				]
			}`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			install := testInstallRoot(t)
			if c.seed != nil {
				seedSession(t, root, "synthetic", *c.seed)
			}
			for rel, content := range c.extraFiles {
				writeFixtureFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
			}
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
				t.Setenv(key, root)
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			t.Setenv("AIOS_SUBAGENT_CLIENT", "")
			for key, value := range c.runtimeEnv {
				t.Setenv(key, value)
			}
			app, err := collaboration.New(collaboration.Config{
				Workspace:    root,
				Installation: install,
				Caller:       execution.LaunchContext{CWD: root, InstallRoot: install, Env: os.Environ()},
				Registry:     fixtureRegistry{runtime: c.agent, provider: c.provider, team: c.teamSupported},
				ModelClients: clients,
				Actions:      fixtureActions{},
				Output:       io.Discard,
				Error:        io.Discard,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			actual, err := app.Team.Orchestrate(context.Background(), c.options)
			if c.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error %q; native accepted", c.wantErr)
				}
				if err.Error() != c.wantErr {
					t.Fatalf("error native=%q want=%q", err.Error(), c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if actual.ExitCode != c.wantExit {
				t.Fatalf("exit native=%d want=%d", actual.ExitCode, c.wantExit)
			}
			gb, err := p.MarshalJSONValue(actual.Report)
			if err != nil {
				t.Fatal(err)
			}
			var got any
			if err = json.Unmarshal(gb, &got); err != nil {
				t.Fatal(err)
			}
			got = withoutGeneratedAt(got)
			if c.exactReport != "" {
				var want any
				if err = json.Unmarshal([]byte(c.exactReport), &want); err != nil {
					t.Fatal(err)
				}
				want = withoutGeneratedAt(want)
				diffs := []string{}
				differences("report", got, want, &diffs)
				if len(diffs) > 0 {
					t.Fatal(strings.Join(diffs, "\n"))
				}
			}
			if c.check != nil {
				c.check(t, got.(map[string]any))
			}
		})
	}
}
