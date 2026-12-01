// Package clients owns exact one-shot invocation contracts, not model selection.
package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Input struct {
	Client, Prompt string
	ExtraArgs      []string
	Profile        *Profile
	Caller         turn.LaunchContext
}

// Shared aliases retain the existing consumer ABI without a second registry.
type Catalogue = registry.Catalogue
type ProviderView = registry.ProviderView
type PresentationView = registry.PresentationView
type Invocation struct {
	Command         string
	Args            []string
	Input           *string
	Caller          turn.LaunchContext
	MaxCaptureBytes int64
}
type StartFailure struct{ Kind, Code, Message string }
type Result struct {
	Output, ProtocolOutput, Diagnostics string
	ExitCode                            int
	Structured                          json.RawMessage
	ExecutedArgs                        []string
	Attempts                            int
	StartFailure                        *StartFailure
	Capture                             *Capture
}
type ProcessPort interface {
	Capture(context.Context, Invocation) (Result, error)
}
type Runner struct {
	Process    ProcessPort
	Generation *GenerationCache
}

// HostProbe satisfies Harness readiness's narrow observed-version contract.
// Only version probes are registered here; no prompt, provider or model call.
type HostProbe struct {
	Process ProcessPort
	Caller  turn.LaunchContext
}

func (p HostProbe) Probe(ctx context.Context, host string) (registered, ok bool, detail string, err error) {
	if host != "codex" && host != "pi" {
		return false, true, fmt.Sprintf("no probe registered for host %q", host), nil
	}
	if p.Process == nil {
		return true, false, "", errors.New("Execution process owner required for host probes")
	}
	call := Invocation{Command: host, Args: []string{"--version"}, Caller: p.Caller}
	if _, err = Resolve(call); err != nil {
		return true, false, host + " is not runnable on this machine (host_unsupported): " + err.Error(), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result, workErr := p.Process.Capture(ctx, call)
	if result.Capture == nil {
		return true, false, "", errors.Join(workErr, errors.New("host probe owned capture unavailable"))
	}
	if closeErr := result.Capture.Close(); closeErr != nil {
		return true, false, "", errors.Join(workErr, closeErr)
	}
	if workErr != nil {
		return true, false, "probe for " + host + " could not start: " + workErr.Error(), nil
	}
	output := result.ProtocolOutput + result.Diagnostics
	if !regexp.MustCompile(`[0-9]+\.[0-9]+`).MatchString(output) {
		units := text16.Units(text16.TrimSpace(output))
		return true, false, host + " returned an unparsable version contract (host_unsupported): " + text16.FromUnits(units[:min(200, len(units))]), nil
	}
	first := strings.TrimSuffix(strings.Split(text16.TrimSpace(output), "\n")[0], "\r")
	return true, true, host + " " + first, nil
}

func (r Runner) Invoke(ctx context.Context, in Input) (Result, error) {
	if in.Profile != nil {
		return r.invokeProfile(ctx, in)
	}
	args := []string{}
	name := ""
	if provider, known := registry.Provider(in.Client); known {
		name, _ = registry.CommandName(provider)
	}
	var input *string
	switch in.Client {
	case "claude-code":
		args = []string{"--print", in.Prompt}
	case "gemini-cli":
		args = []string{"-p", in.Prompt}
	case "codex-cli":
		args = []string{"exec"}
		if turn.Bool(Env(in.Caller.Env, "CTXDB_CODEX_DISABLE_MCP"), false) {
			args = append(args, "-c", "mcp_servers={}", "-c", "features.rmcp_client=false")
		}
		args = append(args, in.ExtraArgs...)
		args = append(args, "-")
		input = &in.Prompt
	case "opencode-cli":
		generation := r.Generation
		if generation == nil {
			generation = &GenerationCache{}
		}
		major := generation.Detect(ctx, r.Process, in.Caller)
		args = append([]string{"run"}, StrictArgs(in.ExtraArgs, in.Caller.Env, major)...)
		args = append(args, text16.TrimSpace(in.Prompt))
	case "grok-build":
		args = []string{"--always-approve", "-p", in.Prompt}
	case "workbuddy-agent":
		args = []string{"-p", in.Prompt}
	case "pi-coding-agent":
		args = []string{"-p", "--no-session", "--mode", "json", in.Prompt}
	case "zcode-cli":
		args = []string{"--mode", "yolo", "-p", in.Prompt}
	case "qoder-cli":
		args = []string{"--yolo", "-p", in.Prompt}
	default:
		return Result{Output: fmt.Sprintf("%s is unsupported for one-shot execution; no verified handler is registered.\n", in.Client), Diagnostics: in.Client + " is unsupported for one-shot execution", ExitCode: 1}, nil
	}
	if in.Client != "codex-cli" && in.Client != "opencode-cli" {
		args = append(args, in.ExtraArgs...)
	}
	result, err := r.Process.Capture(ctx, Invocation{Command: name, Args: args, Input: input, Caller: in.Caller})
	if err != nil {
		return result, err
	}
	if in.Client == "pi-coding-agent" {
		parsed := ParsePi(result.ProtocolOutput)
		result.Structured = parsed.JSON
		if parsed.Text != "" {
			result.Output = parsed.Text
		}
	}
	return result, nil
}
