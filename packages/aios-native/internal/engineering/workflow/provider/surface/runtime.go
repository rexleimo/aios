package surface

import (
	"bytes"
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var required = []string{"package.json", "src/index.mjs", "bin/rex-harness.mjs", "skill-sources/rex-workflow/SKILL.md"}

type CommandRunner func(context.Context, string, []string, string) (int, string, error)
type Preparation struct {
	Root    string
	Fix     bool
	Surface Config
	Run     CommandRunner
	Log     func(string)
}

func IsRuntime(root string) bool {
	for _, name := range []string{"scripts/aios.mjs", ".gitmodules", "rex-harness"} {
		if exists(filepath.Join(root, name)) {
			return true
		}
	}
	return false
}
func Inspect(root string) j.Value {
	root, _ = filepath.Abs(root)
	rex := filepath.Join(root, "rex-harness")
	missing := j.Arr()
	for _, name := range required {
		if !exists(filepath.Join(rex, name)) {
			missing.Items = append(missing.Items, j.Str(name))
		}
	}
	version := ""
	if raw, err := os.ReadFile(filepath.Join(rex, "package.json")); err == nil {
		if v, e := j.Parse(raw); e == nil && v.Get("version").Kind == j.String {
			version = v.Get("version").Text
		}
	}
	return p.Object("ready", len(missing.Items) == 0, "rootDir", root, "rexRoot", rex, "missing", missing, "version", version)
}
func runGit(ctx context.Context, executable string, args []string, root string) (int, string, error) {
	var stdout, stderr bytes.Buffer
	cmd, cleanup, err := process.Start(ctx, process.Spec{Path: executable, Args: args, Cwd: root}, &stdout, &stderr)
	if err != nil {
		return -1, "", err
	}
	defer cleanup()
	err = cmd.Wait()
	status := 0
	if err != nil {
		if cmd.ProcessState == nil {
			return -1, stderr.String(), err
		}
		status = cmd.ProcessState.ExitCode()
	}
	return status, stderr.String(), nil
}
func Ensure(ctx context.Context, input Preparation) (j.Value, error) {
	current := Inspect(input.Root)
	current.Set("attemptedFix", j.Bool(false))
	current.Set("fixHint", j.Str(""))
	if current.Get("ready").Bool {
		return current, nil
	}
	root := p.S(current.Get("rootDir"))
	modules := exists(filepath.Join(root, ".gitmodules"))
	hint := "Reinstall the AIOS release that bundles rex-harness, or clone the source with --recurse-submodules."
	if modules {
		hint = fmt.Sprintf("Run: git -C \"%s\" submodule update --init --recursive -- rex-harness", root)
	}
	current.Set("fixHint", j.Str(hint))
	if !input.Fix || !modules {
		return current, nil
	}
	git, err := exec.LookPath("git")
	if err != nil {
		current.Set("fixHint", j.Str("Git is required to initialize the rex-harness submodule. Install Git and rerun AIOS setup."))
		return current, nil
	}
	if input.Log != nil {
		input.Log("+ initialize required rex-harness submodule")
	}
	runner := input.Run
	if runner == nil {
		runner = runGit
	}
	status, stderr, err := runner(ctx, git, []string{"submodule", "update", "--init", "--recursive", "--", "rex-harness"}, root)
	if err != nil {
		return j.Value{}, err
	}
	if status == 0 {
		current = Inspect(root)
	}
	current.Set("attemptedFix", j.Bool(true))
	if current.Get("ready").Bool {
		hint = ""
	} else if stderr != "" {
		hint += " (" + strings.TrimSpace(stderr) + ")"
	}
	current.Set("fixHint", j.Str(hint))
	return current, nil
}
func Prepare(ctx context.Context, input Preparation) (j.Value, error) {
	root, err := filepath.Abs(input.Root)
	if err != nil {
		return j.Value{}, err
	}
	if !IsRuntime(root) {
		return p.Object("runtime", false, "rex", nil, "reconciliation", nil), nil
	}
	input.Root = root
	rex, err := Ensure(ctx, input)
	if err != nil {
		return j.Value{}, err
	}
	result := p.Object("runtime", true, "rex", rex, "reconciliation", nil)
	if !rex.Get("ready").Bool {
		return result, nil
	}
	reconciliation, err := Reconcile(ctx, input.Surface)
	if err != nil {
		reconciliation = report("inspection-failed")
		if input.Log != nil {
			input.Log("[warn] legacy workflow projection inspection failed: " + err.Error())
		}
	}
	result.Set("reconciliation", reconciliation)
	return result, nil
}
