package initialization

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type Agent struct{ ID, CLI, Bridge, Config, Hook string }

// Declaration order and workbuddy's absence are original agent-config.mjs facts.
var Agents = []Agent{
	{"claude", "claude", "claude-code", "CLAUDE.md", ".claude/settings.local.json"},
	{"codex", "codex", "codex-cli", "AGENTS.md", ""},
	{"gemini", "gemini", "gemini-cli", "GEMINI.md", ".gemini/settings.json"},
	{"opencode", "opencode", "opencode-cli", "AGENTS.md", ""},
	{"hermes", "hermes", "hermes-agent", "AGENTS.md", ""},
	{"grok", "grok", "grok-build", "AGENTS.md", ""},
	{"pi", "pi", "pi-coding-agent", "AGENTS.md", ""},
	{"zcode", "zcode", "zcode-cli", "AGENTS.md", ""},
	{"qoder", "qoder", "qoder-cli", "AGENTS.md", ""},
}

func agent(id string) (Agent, bool) {
	for _, a := range Agents {
		if a.ID == id {
			return a, true
		}
	}
	return Agent{}, false
}
func validateAgent(id string) error {
	if id == "" {
		return nil
	}
	if _, ok := agent(id); ok {
		return nil
	}
	return fmt.Errorf("Unknown agent: %s. Supported: claude, codex, gemini, opencode, hermes, grok, workbuddy, pi, zcode, qoder", id)
}

type ExecutableDetector struct {
	Which       string
	Environment []string
	Cwd         string
}

func (d ExecutableDetector) Installed(ctx context.Context, cli string) bool {
	executable := d.Which
	var err error
	if executable == "" {
		executable, err = exec.LookPath("which")
		if err != nil {
			return false
		}
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var out strings.Builder
	child, err := native.StartOwned(bounded, native.Spec{Path: executable, Args: []string{cli}, Cwd: d.Cwd, Env: d.Environment}, nil, &out, io.Discard)
	if err != nil {
		return false
	}
	r, waitErr := child.Wait()
	closeErr := child.Close()
	return waitErr == nil && closeErr == nil && r.ChildExit == 0 && r.ReadersJoined && r.InputJoined && r.OwnedTreeGone && r.CleanupError == nil && strings.TrimSpace(out.String()) != ""
}
func (s *Service) selectAgents(ctx context.Context, r Request) []string {
	if r.Agent != "" {
		return []string{r.Agent}
	}
	result := []string{}
	for _, a := range Agents {
		if r.All || s.config.Detector.Installed(ctx, a.CLI) {
			result = append(result, a.ID)
		}
	}
	return result
}
