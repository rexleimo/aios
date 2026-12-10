package nativesource_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces"
	producers "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers"
	source "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source"
	f "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

var _ producers.ProjectionSource = (*source.Source)(nil)

func TestCanonicalPublicClientsRoundTripWithExistingApplication(t *testing.T) {
	oracle := original(t)
	ctx := context.Background()
	for _, client := range []string{"workbuddy", "pi", "zcode", "qoder"} {
		t.Run(client, func(t *testing.T) {
			target := t.TempDir()
			before := "# Actual user instruction\nRetain this section.\n"
			file := filepath.Join(target, "AGENTS.md")
			if err := os.WriteFile(file, []byte(before), 0600); err != nil {
				t.Fatal(err)
			}
			s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target})
			if err != nil {
				t.Fatal(err)
			}
			application := &p.Service{Files: f.ProjectionStore{}}
			options := l.Options{Client: client}
			dry := options
			dry.DryRun = true
			plans, err := s.Plan(ctx, dry, "install")
			if err != nil {
				t.Fatal(err)
			}
			if err = application.ApplyClientProjections(ctx, plans); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(file)
			if err != nil || string(after) != before {
				t.Fatal("canonical dry-run changed user file")
			}
			rows, err := os.ReadDir(target)
			if err != nil || len(rows) != 1 {
				t.Fatal("canonical dry-run wrote metadata")
			}
			for iteration := 0; iteration < 2; iteration++ {
				plans, err = s.Plan(ctx, options, "install")
				if err != nil {
					t.Fatal(err)
				}
				if len(plans) != 1 || plans[0].Client != client {
					t.Fatal("wrong canonical client plan")
				}
				if err = application.ApplyClientProjections(ctx, plans); err != nil {
					t.Fatal(err)
				}
				if err = s.Inspect(ctx, options); err != nil {
					t.Fatal(err)
				}
				after, err = os.ReadFile(file)
				if err != nil || !strings.Contains(string(after), before) || strings.Count(string(after), "<!-- AIOS NATIVE BEGIN -->") != 1 {
					t.Fatal("canonical install/reinstall lost user content or duplicated block")
				}
			}
			plans, err = s.Plan(ctx, options, "uninstall")
			if err != nil {
				t.Fatal(err)
			}
			if err = application.ApplyClientProjections(ctx, plans); err != nil {
				t.Fatal(err)
			}
			after, err = os.ReadFile(file)
			if err != nil || string(after) != before {
				t.Fatal("canonical uninstall changed user content")
			}
			if err = s.Inspect(ctx, options); err != nil {
				t.Fatalf("doctor rejected clean uninstalled canonical client: %v", err)
			}
		})
	}
}

func fixture(t *testing.T) (string, string) {
	t.Helper()
	root, target := t.TempDir(), t.TempDir()
	for file, body := range map[string]string{
		"scripts/lib/clients/native/routing/route-commands/constants.mjs":      `export const CLIENT_LAYOUTS = {}; export const ROUTE_COMMANDS = [];`,
		"scripts/lib/foundation/clients/selection/core/definitions.mjs":        `export const CLIENT_DEFINITIONS = Object.freeze({hermes:Object.freeze({capabilities:Object.freeze(['skills','native','harness']),instructionFileName:'AGENTS.md',nativeProjectSourceFile:'AGENTS.md',projectSkillRoot:'.hermes/skills',nativeMetadataRoot:'.hermes',runtimeClientId:'hermes-agent'})});`,
		"config/native-sync-manifest.json":                                     `{"schemaVersion":1,"managedBy":"aios","markers":{"markdownBegin":"<!-- AIOS NATIVE BEGIN -->","markdownEnd":"<!-- AIOS NATIVE END -->"},"clients":{"hermes":{"tier":"compatibility","metadataRoot":".hermes","outputs":["AGENTS.md",".hermes/skills"]}}}`,
		"client-sources/native-base/shared/partials/core/core-instructions.md": "# Shared canonical instruction\nUse real evidence.\n",
	} {
		file = filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root, target
}

func TestPlanAndActualApplicationPreserveUserInstructions(t *testing.T) {
	root, target := fixture(t)
	ctx := context.Background()
	file := filepath.Join(target, "AGENTS.md")
	original := "# User instructions\nKeep my section.\n"
	if err := os.WriteFile(file, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := source.New(source.Config{SourceRoot: root, TargetRoot: target})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.Plan(ctx, l.Options{Client: "hermes"}, "install")
	if err != nil {
		t.Fatal(err)
	}
	application := &p.Service{Files: f.ProjectionStore{}}
	if err = application.ApplyClientProjections(ctx, plans); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "# User instructions\nKeep my section.") || !strings.Contains(string(body), "# Shared canonical instruction") {
		t.Fatal("canonical Plan/application lost user or source content")
	}
	if err = s.Inspect(ctx, l.Options{Client: "hermes"}); err != nil {
		t.Fatal(err)
	}
	plans, err = s.Plan(ctx, l.Options{Client: "hermes"}, "uninstall")
	if err != nil {
		t.Fatal(err)
	}
	if err = application.ApplyClientProjections(ctx, plans); err != nil {
		t.Fatal(err)
	}
	body, err = os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != original {
		t.Fatalf("uninstall changed user content: %q", body)
	}
}
func TestPublicNativeUpdateAndMetadataInspection(t *testing.T) {
	root, target := fixture(t)
	ctx := context.Background()
	s, err := source.New(source.Config{SourceRoot: root, TargetRoot: target})
	if err != nil {
		t.Fatal(err)
	}
	application := &p.Service{Files: f.ProjectionStore{}}
	options := l.Options{Client: "hermes"}
	for _, body := range []string{"# First canonical instruction\n", "# Updated canonical instruction\n"} {
		if err = os.WriteFile(filepath.Join(root, "client-sources/native-base/shared/partials/core/core-instructions.md"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		plans, err := s.Plan(ctx, options, "install")
		if err != nil {
			t.Fatal(err)
		}
		if err = application.ApplyClientProjections(ctx, plans); err != nil {
			t.Fatal(err)
		}
		actual, err := os.ReadFile(filepath.Join(target, "AGENTS.md"))
		if err != nil || !strings.Contains(string(actual), body) || strings.Count(string(actual), "<!-- AIOS NATIVE BEGIN -->") != 1 {
			t.Fatal("public update failed or duplicated owned block")
		}
		if err = s.Inspect(ctx, options); err != nil {
			t.Fatal(err)
		}
	}
	metadata := filepath.Join(target, ".hermes/.aios-native-sync.json")
	raw, err := os.ReadFile(metadata)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(raw), `"tier": "compatibility"`, `"tier": "invalid-tier"`, 1)
	if changed == string(raw) {
		t.Fatal("metadata fixture did not change tier")
	}
	if err = os.WriteFile(metadata, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.Inspect(ctx, options); err == nil {
		t.Fatal("doctor ignored metadata drift")
	}
	after, err := os.ReadFile(metadata)
	if err != nil || string(after) != changed {
		t.Fatal("doctor mutated metadata")
	}
}

func TestDoctorNativeUsesRealProjectionInspection(t *testing.T) {
	root, target := fixture(t)
	ctx := context.Background()
	var stdout bytes.Buffer
	config := surfaces.Config{InstallRoot: root, ProjectRoot: target, Output: &stdout}
	projection, err := source.New(source.Config{SourceRoot: root, TargetRoot: target})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := projection.Plan(ctx, l.Options{Client: "hermes"}, "install")
	if err != nil {
		t.Fatal(err)
	}
	if err := (&p.Service{Files: f.ProjectionStore{}}).ApplyClientProjections(ctx, plans); err != nil {
		t.Fatal(err)
	}
	check := func(wantStatus string, wantExit int, flags ...string) {
		t.Helper()
		stdout.Reset()
		args := append([]string{"--native", "--client", "hermes", "--json"}, flags...)
		err := surfaces.Run(ctx, "doctor", args, config)
		if wantExit == 0 && err != nil {
			t.Fatal(err)
		}
		if wantExit != 0 {
			status, ok := err.(interface{ ExitCode() int })
			if !ok || status.ExitCode() != wantExit {
				t.Fatalf("want exit %d, got %v", wantExit, err)
			}
		}
		var report d.Result
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if report.ExitCode != wantExit || len(report.Checks) != 1 || report.Checks[0].ID != "doctor:native" || report.Checks[0].Status != wantStatus {
			t.Fatalf("unexpected report: %+v", report)
		}
	}
	check("ok", 0)
	metadata := filepath.Join(target, ".hermes/.aios-native-sync.json")
	const damaged = `{"schemaVersion":1,"managedBy":"aios","kind":"native-sync","client":"hermes","tier":"invalid"}`
	if err := os.WriteFile(metadata, []byte(damaged), 0600); err != nil {
		t.Fatal(err)
	}
	check("error", 1)
	check("error", 1, "--fix", "--dry-run")
	after, err := os.ReadFile(metadata)
	if err != nil || string(after) != damaged || !strings.Contains(stdout.String(), ".aios-native-sync.json") {
		t.Fatalf("doctor must report drift without writing: %s (%v)", &stdout, err)
	}
	check("ok", 0, "--fix")
	check("ok", 0)
}
