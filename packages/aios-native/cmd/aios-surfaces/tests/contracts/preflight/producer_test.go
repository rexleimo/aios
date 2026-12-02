package preflight_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/diagnostics"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/preflight"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("AIOS_OWNED_QUALITY_TOOL_FIXTURE") == "1" {
		args := os.Args
		for n, arg := range args {
			if arg == "--" {
				args = args[n+1:]
				break
			}
		}
		fmt.Printf("actual-tool-argv=%s\n", strings.Join(args, "|"))
		if len(args) > 1 && args[0] == "run" && args[1] == "typecheck" {
			fmt.Fprint(os.Stderr, "actual types failure\n")
			os.Exit(3)
		}
		if len(args) > 0 && args[0] == "status" {
			os.Exit(0)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func TestQualityProducerRunsClosedChecksAndRetainsActualExit(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "mcp-server"), 0700); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binding, err := diagnostics.Bind(executable)
	if err != nil {
		t.Fatal(err)
	}
	proofs := map[string]process.Termination{}
	tool := diagnostics.Tool{Executable: binding, Prefix: []string{"-test.run=^$", "--"}}
	checks := diagnostics.QualityChecks{NPM: tool, Git: tool, Environment: append(os.Environ(), "AIOS_OWNED_QUALITY_TOOL_FIXTURE=1"), Observe: func(id string, proof process.Termination) { proofs[id] = proof }}
	owner := p.QualityService{Root: root, Checks: checks}
	result, err := owner.Run(context.Background(), p.QualityOptions{Mode: "quick", Profile: "minimal"})
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.ExitCode != 1 || result.Summary != "Ready for PR: NO" || !reflect.DeepEqual(result.FailedChecks, []string{"Types"}) || result.FailureCategory != "quality-types" {
		t.Fatalf("quality result %+v", result)
	}
	if len(result.Checks) != 4 || result.Checks[0].Status != "OK" || result.Checks[1].Detail != "actual types failure\n" || result.Checks[2].Status != "SKIP" || result.Checks[3].Status != "OK" {
		t.Fatalf("checks %+v", result.Checks)
	}
	if proofs["types"].ChildExit != 3 {
		t.Fatalf("nonzero exit was replaced: %+v", proofs["types"])
	}
	for id, proof := range proofs {
		if !proof.ReadersJoined || !proof.InputJoined || !proof.OwnedTreeGone || proof.CleanupError != nil {
			t.Fatalf("%s: %+v", id, proof)
		}
	}
	proofJSON, _ := json.Marshal(proofs)
	t.Logf("actual-quality-process-proofs=%s", proofJSON)
	source := "owner"
	action := p.Identity{Type: "command", SourceID: &source, Command: `aios quality-gate quick --profile minimal`}
	actual, err := (p.Service{Quality: owner}).Execute(context.Background(), p.Request{Identity: action, Family: "quality-gate", Root: root, Quality: p.QualityOptions{Mode: "quick", Profile: "minimal"}})
	if err != nil || actual.Type != action.Type || actual.Command != action.Command || actual.SourceID == action.SourceID || *actual.SourceID != source || actual.ExitCode == nil || *actual.ExitCode != 1 || actual.Status != "failed" || actual.Runner != "quality-gate" || actual.Summary != "Ready for PR: NO" {
		t.Fatal(actual, err)
	}
	if _, err := checks.Check(context.Background(), "rm -rf /", root, p.QualityOptions{}); err == nil {
		t.Fatal("arbitrary quality command executed")
	}
}

func TestPreflightMissingOwnersAreFailuresAndIdentityIsInert(t *testing.T) {
	owner := p.QualityService{Root: t.TempDir()}
	actual, err := owner.Run(context.Background(), p.QualityOptions{Mode: "quick", Profile: "minimal"})
	if err != nil || actual.OK || actual.ExitCode != 1 || len(actual.FailedChecks) != 3 {
		t.Fatal(actual, err)
	}
	_, err = (p.Service{Doctor: doctor.Service{}}).Execute(context.Background(), p.Request{Identity: p.Identity{Type: "command", Command: "aios doctor --strict"}, Family: "doctor", Doctor: doctor.Options{Strict: true}})
	if err == nil || !strings.Contains(err.Error(), "Workflow readiness owner unavailable") {
		t.Fatal("missing doctor owner was a successful diagnostic", err)
	}
	actualAction, err := (p.Service{}).Execute(context.Background(), p.Request{Identity: p.Identity{Type: "file", Command: "arbitrary inert artifact"}, Family: "quality-gate"})
	if err != nil || actualAction.Status != "skipped" || actualAction.ExitCode != nil {
		t.Fatal(actualAction, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = owner.Run(ctx, p.QualityOptions{}); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestReleaseProducerMatchesActualOriginalHealth(t *testing.T) {
	var fixture struct {
		Cases []struct {
			Name, StatePath, Raw string
			Missing              bool
			Options              struct {
				Recent, MinSamples              int
				MaxFailureRate, MaxFallbackRate float64
			}
			Expected struct {
				ExitCode  int    `json:"exitCode"`
				Error     string `json:"error"`
				StatePath string `json:"statePath"`
				Health    struct {
					Status     string   `json:"status"`
					GatePassed bool     `json:"gatePassed"`
					Reasons    []string `json:"reasons"`
					Metrics    struct {
						Samples                   int `json:"samples"`
						FailureRate, FallbackRate *float64
					} `json:"metrics"`
				} `json:"health"`
			}
		}
	}
	data, err := os.ReadFile("testdata/release-original.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Cases {
		t.Run(row.Name, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, row.StatePath)
			if !row.Missing {
				if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(row.Raw), 0600); err != nil {
					t.Fatal(err)
				}
			}
			failure, fallback := row.Options.MaxFailureRate, row.Options.MaxFallbackRate
			result, err := (p.ReleaseService{}).Run(context.Background(), root, p.ReleaseOptions{Recent: row.Options.Recent, MinSamples: row.Options.MinSamples, MaxFailureRate: &failure, MaxFallbackRate: &fallback, Strict: true})
			if err != nil || result.ExitCode != row.Expected.ExitCode || result.StatePath != row.Expected.StatePath || result.Missing != row.Missing {
				t.Fatal(result, err, row.Expected)
			}
			if !row.Missing {
				expected := row.Expected.Health
				if result.Health.Status != expected.Status || result.Health.Passed != expected.GatePassed || !reflect.DeepEqual(result.Health.Reasons, expected.Reasons) || result.Health.Samples != expected.Metrics.Samples || !reflect.DeepEqual(result.Health.FailureRate, expected.Metrics.FailureRate) || !reflect.DeepEqual(result.Health.FallbackRate, expected.Metrics.FallbackRate) {
					t.Fatalf("actual=%+v source=%+v", result.Health, expected)
				}
				after, err := os.ReadFile(file)
				if err != nil || string(after) != row.Raw {
					t.Fatal("release observation changed state", err)
				}
			}
			action, err := (p.Service{}).Execute(context.Background(), p.Request{Identity: p.Identity{Type: "command", Command: "aios release-status --strict --format json"}, Family: "release-status", Root: root, Release: p.ReleaseOptions{Recent: row.Options.Recent, MinSamples: row.Options.MinSamples, MaxFailureRate: &failure, MaxFallbackRate: &fallback}})
			if err != nil || action.Runner != "release-status" || action.ExitCode == nil {
				t.Fatal(action, err)
			}
			if row.Missing {
				if action.Status != "passed" || *action.ExitCode != 0 || action.Summary != "release state unavailable (guard bypassed)" {
					t.Fatal(action)
				}
			} else if *action.ExitCode != result.ExitCode {
				t.Fatal(action, result)
			}
		})
	}
}
