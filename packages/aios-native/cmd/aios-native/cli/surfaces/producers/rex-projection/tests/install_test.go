package rexprojection_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	r "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/rex-projection"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if native.Worker() {
		return
	}
	if os.Getenv("AIOS_REX_PROJECTION_TEST_FIXTURE") == "1" {
		runRexProjectionFixture()
		return
	}
	os.Exit(m.Run())
}

func TestActualPublicRexTenClientsAgainstOriginalLifecycle(t *testing.T) {
	for _, id := range []string{"codex", "claude", "gemini", "opencode", "hermes", "grok", "workbuddy", "pi", "zcode", "qoder"} {
		t.Run(id, func(t *testing.T) {
			service, roots := fixture(t)
			o := l.Options{Client: id, Scope: "project"}
			got, err := service.InstallSelected(context.Background(), o, []string{id})
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != "installed" || len(got.Installed) == 0 || !reflect.DeepEqual(got.Clients, []string{id}) || len(got.Conflicts) != 0 || len(got.Errors) != 0 {
				t.Fatal("no actual projection installed", got)
			}
			target := filepath.Join(service.Workspace, roots[id])
			before := snapshot(t, target)
			if len(before) == 0 {
				t.Fatal("installed target tree is empty")
			}
			skill := filepath.Join(target, "rex-workflow/SKILL.md")
			if _, err := os.Stat(skill); err != nil {
				t.Fatalf("expected rex-workflow/SKILL.md to be installed: %v", err)
			}
			again, err := service.InstallSelected(context.Background(), o, []string{id})
			if err != nil {
				t.Fatal(err)
			}
			if again.Status != "unchanged" || len(again.Installed) != 0 || len(again.Conflicts) != 0 || len(again.Errors) != 0 {
				t.Fatal(again)
			}
			if !reflect.DeepEqual(before, snapshot(t, target)) {
				t.Fatal("idempotent reinstall altered installed bytes")
			}
			put(t, skill, []byte("# User-managed workflow\n"))
			edited := snapshot(t, target)
			conflict, err := service.InstallSelected(context.Background(), o, []string{id})
			var incomplete *r.Incomplete
			if !errors.As(err, &incomplete) || conflict.Status != "conflicts" || len(conflict.Conflicts) == 0 || len(conflict.Errors) != 0 {
				t.Fatalf("transport success hid actual conflict: %+v %v", conflict, err)
			}
			if !reflect.DeepEqual(edited, snapshot(t, target)) {
				t.Fatal("canonical conflict overwrote user bytes")
			}
		})
	}
}
func TestActualPublicRexGlobalSelectionAndInterruptedBackupRecovery(t *testing.T) {
	service, _ := fixture(t)
	o := l.Options{Scope: "global"}
	selected := []string{" codex ", "claude", "codex"}
	installed, err := service.InstallSelected(context.Background(), o, selected)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(installed.Clients, []string{"codex", "claude"}) {
		t.Fatal(installed.Clients)
	}
	target := filepath.Join(service.Homes["codex"], "skills")
	skill := filepath.Join(target, "rex-workflow")
	before := snapshot(t, skill)
	backup := filepath.Join(target, ".rex-backup-rex-workflow-interrupted-test")
	if err = os.Rename(skill, backup); err != nil {
		t.Fatal(err)
	}
	recovered, err := service.InstallSelected(context.Background(), l.Options{Scope: "global"}, []string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	if len(recovered.Recoveries) != 1 || recovered.Recoveries[0]["kind"] != "restored-interrupted-backup" {
		t.Fatal("canonical recovery lost", recovered)
	}
	if !reflect.DeepEqual(before, snapshot(t, skill)) {
		t.Fatal("restored backup bytes changed")
	}
	if _, err = os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("backup was not restored", err)
	}
	again, err := service.InstallSelected(context.Background(), o, selected)
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != "unchanged" || !reflect.DeepEqual(again.Clients, []string{"codex", "claude"}) || len(again.Installed) != 0 || len(again.Conflicts) != 0 || len(again.Errors) != 0 {
		t.Fatalf("post-recovery reinstall expected unchanged: %+v", again)
	}
}
func TestRuntimeAuthenticationAndPreviewHaveNoProjectionSideEffects(t *testing.T) {
	for _, mode := range []string{"executable-pin", "package-file", "unmanifested-file", "manifest-pin", "precancel", "preview"} {
		t.Run(mode, func(t *testing.T) {
			service, _ := fixture(t)
			o := l.Options{Client: "codex", Scope: "project"}
			before := snapshot(t, service.Workspace)
			ctx := context.Background()
			switch mode {
			case "executable-pin":
				service.Runtime.ExecutableSHA256 = string(make([]byte, 64))
			case "package-file":
				put(t, filepath.Join(service.Runtime.PackageRoot, "src/index.mjs"), []byte("throw Error('must not execute');"))
			case "unmanifested-file":
				put(t, filepath.Join(service.Runtime.PackageRoot, "src/unmanifested.mjs"), []byte("throw Error('must not execute');"))
			case "manifest-pin":
				service.Runtime.ManifestSHA256 = string(make([]byte, 64))
			case "precancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "preview":
				service.Runtime = r.Runtime{}
				o.DryRun = true
			}
			report, err := service.InstallSelected(ctx, o, []string{"codex"})
			if mode == "preview" {
				if err != nil || report.Status != "would-install" {
					t.Fatal(report, err)
				}
			} else if err == nil {
				t.Fatal("invalid runtime/cancel accepted")
			}
			if mode == "precancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, snapshot(t, service.Workspace)) {
				t.Fatal("authentication/preview/cancellation wrote projection")
			}
		})
	}
}
func TestEntryOnlyModeProjectsOnlyRexWorkflowAndPrunesSecondaries(t *testing.T) {
	service, roots := fixture(t)
	ctx := context.Background()
	full, err := service.InstallSelected(ctx, l.Options{Client: "codex", Scope: "project", RexProjectionMode: "full"}, []string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(service.Workspace, roots["codex"])
	entries, err := os.ReadDir(target)
	if err != nil || len(entries) <= 1 {
		t.Fatalf("expected full projection with multiple skills, got len=%d err=%v", len(entries), err)
	}
	_ = full
	entryOnly, err := service.InstallSelected(ctx, l.Options{Client: "codex", Scope: "project", RexProjectionMode: "entry-only"}, []string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	if entryOnly.Status != "installed" && entryOnly.Status != "unchanged" {
		t.Fatal(entryOnly)
	}
	after, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 || after[0].Name() != "rex-workflow" {
		t.Fatalf("expected only rex-workflow after entry-only projection, got %v", after)
	}

	// Preserve unmanaged user-owned dir and ensure mode="auto" keeps entry-only.
	userDir := filepath.Join(target, "user-custom-skill")
	put(t, filepath.Join(userDir, "SKILL.md"), []byte("# user custom\n"))
	autoKeep, err := service.InstallSelected(ctx, l.Options{Client: "codex", Scope: "project", RexProjectionMode: "auto"}, []string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	if autoKeep.Status != "installed" && autoKeep.Status != "unchanged" {
		t.Fatal(autoKeep)
	}
	afterAuto, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range afterAuto {
		names = append(names, item.Name())
	}
	if !reflect.DeepEqual(names, []string{"rex-workflow", "user-custom-skill"}) {
		t.Fatalf("expected [rex-workflow user-custom-skill] after auto update, got %v", names)
	}
	if got := string(read(t, filepath.Join(userDir, "SKILL.md"))); got != "# user custom\n" {
		t.Fatalf("unmanaged user dir mutated: %q", got)
	}
}
