package hooks

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	a "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	f "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

type Target struct{ Agent, Workspace, InstallRoot string }
type Env struct{ Name, Value string }
type Invocation struct {
	Executable  string
	Args        []string
	Environment []Env
}
type Bindings struct {
	Runtime                     d.Runtime
	SaveGuard, Rewrite, Offload Invocation
}

// Runtime is the native hook execution owner. Resolve must resolve actual
// implemented handlers, or return unavailable. It is never a caller JSON payload.
type Runtime interface {
	Resolve(context.Context, Target) (Bindings, error)
}
type MissingRuntime struct{}

func (*MissingRuntime) Error() string {
	return "canonical native init hook execution bindings unavailable: save-guard/rewrite/offload"
}

type Service struct {
	Runtime     Runtime
	Artifacts   d.Artifact
	InstallRoot string
}

var safe = regexp.MustCompile(`^[A-Za-z0-9_./:@=-]+$`)
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func Quote(value string) string {
	if safe.MatchString(value) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
func command(call Invocation, selected d.Runtime) (string, error) {
	if call.Executable != selected.Executable || len(call.Args) == 0 {
		return "", fmt.Errorf("hook invocation must use the authenticated native executable and an implemented operation")
	}
	words := []string{}
	for _, env := range call.Environment {
		if !envName.MatchString(env.Name) {
			return "", fmt.Errorf("invalid hook environment name")
		}
		words = append(words, env.Name+"="+Quote(env.Value))
	}
	words = append(words, Quote(call.Executable))
	for _, arg := range call.Args {
		words = append(words, Quote(arg))
	}
	return strings.Join(words, " "), nil
}
func (s *Service) Resolve(ctx context.Context, workspace, agent string) (Commands, error) {
	if s == nil || s.Runtime == nil {
		return Commands{}, &MissingRuntime{}
	}
	binding, err := s.Runtime.Resolve(ctx, Target{Agent: agent, Workspace: workspace, InstallRoot: s.InstallRoot})
	if err != nil {
		return Commands{}, err
	}
	auth := s.Artifacts
	if auth == nil {
		auth = a.NativeRuntime{}
	}
	selected, err := auth.Authenticate(ctx, s.InstallRoot)
	if err != nil {
		return Commands{}, err
	}
	if selected != binding.Runtime {
		return Commands{}, fmt.Errorf("init hook runtime identity changed before projection")
	}
	result := Commands{}
	result.SaveGuard, err = command(binding.SaveGuard, selected)
	if err != nil {
		return result, err
	}
	if agent == "claude" {
		result.Rewrite, err = command(binding.Rewrite, selected)
		if err != nil {
			return result, err
		}
		result.Offload, err = command(binding.Offload, selected)
	}
	return result, err
}
func (s *Service) Apply(ctx context.Context, workspace, agent string, dry bool) (Result, error) {
	relative := ""
	switch agent {
	case "claude":
		relative = ".claude/settings.local.json"
	case "gemini":
		relative = ".gemini/settings.json"
	default:
		return Result{}, nil
	}
	commands, err := s.Resolve(ctx, workspace, agent)
	if err != nil {
		return Result{}, err
	}
	file := filepath.Join(workspace, relative)
	raw, _ := os.ReadFile(file)
	next, result, err := Render(raw, agent, commands, dry)
	result.Path = file
	if err != nil || len(next) == 0 {
		return result, err
	}
	return result, (f.ProjectionStore{}).Write(ctx, file, next)
}
