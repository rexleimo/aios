package nativesource_test

import (
	"context"
	"encoding/json"
	source "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source"
	f "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type nativeRuntime struct{}

// This acceptance scenario stays RED until the separate application owner admits
// canonical ownership operations. Negative capability tests cannot replace it.
func TestFullCanonicalPlanAndApplicationRoundTrip(t *testing.T) {
	oracle := original(t)
	ctx := context.Background()
	target, home := t.TempDir(), t.TempDir()
	file := filepath.Join(target, "AGENTS.md")
	before := []byte("# user instructions\nRetain this section.\n")
	if err := os.WriteFile(file, before, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target, Homes: map[string]string{"opencode": home}, Runtime: nativeRuntime{}})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.Plan(ctx, l.Options{Client: "opencode"}, "install")
	if err != nil {
		t.Fatal(err)
	}
	application := &p.Service{Files: f.ProjectionStore{}}
	if err = application.ApplyClientProjections(ctx, plans); err != nil {
		t.Fatal(err)
	}
	if err = s.Inspect(ctx, l.Options{Client: "opencode"}); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(after), string(before)) {
		t.Fatal("full install lost user instructions")
	}
	if _, err = os.Stat(filepath.Join(target, ".opencode/agents/rex-planner.md")); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(home, "commands/team.md")); err != nil {
		t.Fatal(err)
	}
	plans, err = s.Plan(ctx, l.Options{Client: "opencode"}, "uninstall")
	if err != nil {
		t.Fatal(err)
	}
	if err = application.ApplyClientProjections(ctx, plans); err != nil {
		t.Fatal(err)
	}
	after, err = os.ReadFile(file)
	if err != nil || string(after) != string(before) {
		t.Fatal("full uninstall changed user instructions")
	}
	if _, err = os.Stat(filepath.Join(target, ".opencode/agents/rex-planner.md")); err != nil {
		t.Fatal("native uninstall removed agent owned by separate agents component")
	}
	if _, err = os.Stat(filepath.Join(home, "commands/team.md")); !os.IsNotExist(err) {
		t.Fatal("native uninstall left managed route")
	}
}
func TestOriginalNodeNativeRemovalAndCleanDoctorContracts(t *testing.T) {
	raw, err := os.ReadFile("testdata/application-contracts.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		NativeUninstallPreservesAgent bool
		CleanUserOnlyDoctor           struct {
			Issues          []any
			MetadataPresent bool
		}
	}
	if err = json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	if !expected.NativeUninstallPreservesAgent || len(expected.CleanUserOnlyDoctor.Issues) != 0 || expected.CleanUserOnlyDoctor.MetadataPresent {
		t.Fatal("frozen original Node observation differs from declared contract")
	}
	oracle := original(t)
	target := t.TempDir()
	s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(target, "AGENTS.md"), []byte("# user-only workspace\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.Inspect(context.Background(), l.Options{Client: "workbuddy"}); err != nil {
		t.Fatalf("doctor differs from original clean-uninstalled behavior: %v", err)
	}
	if err = os.Rename(filepath.Join(oracle.Root, "agent-sources"), filepath.Join(oracle.Root, "agent-sources-disabled")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(target, ".opencode/agents")
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: rex-planner\n---\n\n<!-- AIOS-GENERATED: orchestrator-agents v1 -->\nowned\n<!-- END AIOS-GENERATED -->\n"
	file := filepath.Join(dir, "rex-planner.md")
	if err = os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	s, err = source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target, Homes: map[string]string{"opencode": t.TempDir()}, Runtime: nativeRuntime{}})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.Plan(context.Background(), l.Options{Client: "opencode"}, "uninstall")
	if err != nil || len(plans) != 1 {
		t.Fatalf("native uninstall touched agent ownership/source or failed: plans=%d err=%v", len(plans), err)
	}
	for _, op := range plans[0].Request.Operations {
		if strings.Contains(filepath.ToSlash(op.TargetPath), ".opencode/agents") {
			t.Fatalf("native uninstall emitted agent operation: %+v", op)
		}
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != body {
		t.Fatal("native uninstall planning changed agent bytes")
	}
}

func (nativeRuntime) Resolve(_ context.Context, id source.CommandID, args []string) (source.Command, error) {
	file, err := os.Executable()
	return source.Command{Executable: file, Args: append([]string{string(id)}, args...)}, err
}

func TestFullCanonicalPublicPlanEmitsRouteFileWithoutMutatingFilesystem(t *testing.T) {
	oracle := original(t)
	for _, client := range []string{"opencode", "hermes"} {
		t.Run(client, func(t *testing.T) {
			target, home := t.TempDir(), t.TempDir()
			s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target, Homes: map[string]string{client: home}, Runtime: nativeRuntime{}})
			if err != nil {
				t.Fatal(err)
			}
			plans, err := s.Plan(context.Background(), l.Options{Client: client}, "install")
			if err != nil || len(plans) != 1 {
				t.Fatalf("expected canonical plan for %s, got plans=%d err=%v", client, len(plans), err)
			}
			hasRoute := false
			for _, op := range plans[0].Request.Operations {
				if op.Kind == "canonical-route-file" {
					hasRoute = true
				}
			}
			if !hasRoute {
				t.Fatalf("expected canonical-route-file operation in %s plan", client)
			}
			for _, dir := range []string{target, home} {
				rows, err := os.ReadDir(dir)
				if err != nil || len(rows) != 0 {
					t.Fatal("planning mutated filesystem")
				}
			}
		})
	}
}

func TestPublicPlanRejectsMalformedCanonicalSources(t *testing.T) {
	tests := []struct{ name, file, old, next, want string }{
		{"agent-schema-string", "agent-sources/roles/rex-planner.md", "schemaVersion: 1", "schemaVersion: \"1\"", "schemaVersion"},
		{"agent-unknown-key", "agent-sources/roles/rex-planner.md", "schemaVersion: 1", "schemaVersion: 1\nunknownField: true", "unknown key"},
		{"agent-unknown-role", "agent-sources/roles/rex-planner.md", `role: "planner"`, `role: "unknown"`, "unsupported canonical role"},
		{"agent-prompt-short", "agent-sources/roles/rex-planner.md", "# Planning Agent", "<!-- END AIOS-GENERATED -->", "managed marker"},
		{"agent-workflow-short", "agent-sources/roles/rex-planner.md", `workflowSteps: ["inspect-assigned-scope", "compare-against-aios-contract", "collect-or-name-required-evidence", "return-structured-json-handoff"]`, `workflowSteps: ["only-one"]`, "at least four"},
		{"agent-wrong-handoff", "agent-sources/roles/rex-planner.md", `handoffTarget: "next-phase"`, `handoffTarget: "unverified"`, "handoffTarget"},
		{"manifest-schema-string", "config/native-sync-manifest.json", `"schemaVersion": 1`, `"schemaVersion": "1"`, "schemaVersion"},
		{"agent-manifest-schema-string", "agent-sources/manifest.json", `"schemaVersion": 1`, `"schemaVersion": "1"`, "schemaVersion"},
	}
	for _, item := range tests {
		t.Run(item.name, func(t *testing.T) {
			oracle := original(t)
			file := filepath.Join(oracle.Root, item.file)
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), item.old) {
				t.Fatal("invalid mutation fixture")
			}
			raw = []byte(strings.Replace(string(raw), item.old, item.next, 1))
			if err = os.WriteFile(file, raw, 0600); err != nil {
				t.Fatal(err)
			}
			target := t.TempDir()
			s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target, Runtime: nativeRuntime{}})
			if err != nil {
				t.Fatal(err)
			}
			plans, err := s.Plan(context.Background(), l.Options{Client: "opencode"}, "install")
			if err == nil || !strings.Contains(err.Error(), item.want) || plans != nil {
				t.Fatalf("malformed canonical source accepted or wrong error: %v", err)
			}
			rows, err := os.ReadDir(target)
			if err != nil || len(rows) != 0 {
				t.Fatal("malformed source Plan wrote files")
			}
		})
	}
	for _, mode := range []string{"duplicate-role", "missing-required-role"} {
		t.Run(mode, func(t *testing.T) {
			oracle := original(t)
			roles := filepath.Join(oracle.Root, "agent-sources/roles")
			if mode == "duplicate-role" {
				raw, err := os.ReadFile(filepath.Join(roles, "rex-planner.md"))
				if err != nil {
					t.Fatal(err)
				}
				raw = []byte(strings.ReplaceAll(string(raw), "rex-planner", "alternate-planner"))
				if err = os.WriteFile(filepath.Join(roles, "alternate-planner.md"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Remove(filepath.Join(roles, "rex-planner.md")); err != nil {
					t.Fatal(err)
				}
			}
			s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: t.TempDir(), Runtime: nativeRuntime{}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.Plan(context.Background(), l.Options{Client: "opencode"}, "install")
			if err == nil || !strings.Contains(err.Error(), "role") {
				t.Fatalf("invalid role set accepted: %v", err)
			}
		})
	}
}
