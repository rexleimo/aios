package lifecycle_test

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
)

type workflowDoctor struct {
	ready bool
	calls *[]string
	fixes *[]bool
}

func (w workflowDoctor) Readiness(_ context.Context, fix bool) (d.Readiness, error) {
	*w.calls = append(*w.calls, "rex")
	*w.fixes = append(*w.fixes, fix)
	errors := 0
	if !w.ready {
		errors = 1
	}
	return d.Readiness{Runtime: true, Ready: w.ready, Errors: errors, FixHint: "fixture missing"}, nil
}
func (w workflowDoctor) Reconcile(_ context.Context, dry bool) (d.Reconciliation, error) {
	*w.calls = append(*w.calls, "reconcile")
	*w.fixes = append(*w.fixes, !dry)
	return d.Reconciliation{Status: "removed"}, nil
}

type gateDoctor struct{ calls *[]string }

func (g gateDoctor) Inspect(_ context.Context, id string, _ d.Options) (d.Check, int, error) {
	*g.calls = append(*g.calls, id)
	return d.Check{Status: "ok"}, 0, nil
}
func disabled() []string {
	return []string{"doctor:token-discipline", "doctor:shell", "doctor:skills", "doctor:native", "doctor:security", "doctor:bootstrap", "doctor:browser", "doctor:codemap", "doctor:mcp-build", "doctor:projection-drift"}
}
func TestDoctor(t *testing.T) {
	t.Run("native-only-delegates-without-workflow-readiness", func(t *testing.T) {
		calls := []string{}
		s := d.Service{Gates: gateDoctor{&calls}}
		report, err := s.Run(context.Background(), d.Options{NativeOnly: true})
		if err != nil || report.ExitCode != 0 || !reflect.DeepEqual(calls, []string{"doctor:native"}) {
			t.Fatalf("native-only %+v %v %v", report, calls, err)
		}
	})
	t.Run("effective-warning-lines-original", func(t *testing.T) {
		if d.CountEffectiveWarnLines("[warn] codex not found in PATH\n[warn] claude not found in PATH\n[warn] gemini not found in PATH") != 0 {
			t.Fatal("missing optional clients counted")
		}
		if d.CountEffectiveWarnLines("[warn] rc file not found: /tmp/.zshrc\n[warn] CODEX_HOME directory does not exist (/tmp/.codex)") != 2 {
			t.Fatal("actionable warnings lost")
		}
	})
	t.Run("required-rex-not-disabled-by-profile", func(t *testing.T) {
		calls := []string{}
		fixes := []bool{}
		var output bytes.Buffer
		s := d.Service{Workflow: workflowDoctor{calls: &calls, fixes: &fixes}, Output: &output}
		report, err := s.Run(context.Background(), d.Options{Profile: "minimal", Disabled: disabled()})
		if err != nil || report.ExitCode != 0 || report.EffectiveWarns != 1 {
			t.Fatalf("%+v %v", report, err)
		}
		if !strings.Contains(output.String(), "[error] rex-harness is required") || !reflect.DeepEqual(calls, []string{"rex"}) {
			t.Fatal(output.String(), calls)
		}
		strict, err := s.Run(context.Background(), d.Options{Strict: true, Profile: "minimal", Disabled: disabled()})
		if err != nil || strict.ExitCode != 1 {
			t.Fatalf("strict %+v %v", strict, err)
		}
	})
	t.Run("fix-reconciles-only-after-readiness", func(t *testing.T) {
		calls := []string{}
		fixes := []bool{}
		s := d.Service{Workflow: workflowDoctor{ready: true, calls: &calls, fixes: &fixes}}
		_, err := s.Run(context.Background(), d.Options{Fix: true, Profile: "minimal", Disabled: disabled()})
		if err != nil || !reflect.DeepEqual(calls, []string{"rex", "reconcile"}) || !reflect.DeepEqual(fixes, []bool{true, true}) {
			t.Fatalf("%v %v %v", calls, fixes, err)
		}
		calls = nil
		fixes = nil
		_, err = s.Run(context.Background(), d.Options{Fix: true, DryRun: true, Profile: "minimal", Disabled: disabled()})
		if err != nil || !reflect.DeepEqual(fixes, []bool{false, false}) {
			t.Fatalf("dry-run repaired %v %v", fixes, err)
		}
	})
	t.Run("profile-and-disabled-gates", func(t *testing.T) {
		calls := []string{}
		fixes := []bool{}
		gateCalls := []string{}
		s := d.Service{Workflow: workflowDoctor{ready: true, calls: &calls, fixes: &fixes}, Gates: gateDoctor{&gateCalls}}
		_, err := s.Run(context.Background(), d.Options{Profile: "minimal", Disabled: []string{"doctor:shell"}})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range gateCalls {
			if id == "doctor:shell" || id == "doctor:browser" || id == "doctor:mcp-build" {
				t.Fatalf("disabled gate ran %s", id)
			}
		}
	})
	t.Run("public-adapter-canonical-runtime-readiness", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "scripts/aios.mjs", "source runtime marker only\n")
		before := identity(t, root)
		var output bytes.Buffer
		err := cli.Run(context.Background(), "doctor", []string{"--profile", "minimal", "--strict", "--dry-run"}, cli.Config{ProjectRoot: root, InstallRoot: root, Output: &output})
		if err == nil || !strings.Contains(output.String(), "rex-harness is required") || !reflect.DeepEqual(before, identity(t, root)) {
			t.Fatalf("%v\n%s", err, output.String())
		}
	})
}
