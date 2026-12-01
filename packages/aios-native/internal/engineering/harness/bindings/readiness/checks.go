// Package readiness observes native Harness prerequisites without starting clients.
package readiness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Registry interface {
	Command(context.Context, string) (string, error)
	WorkspaceFacts(context.Context) ([]string, []string, error)
}
type HostProbe interface {
	Probe(context.Context, string) (registered, ok bool, detail string, err error)
}
type Checks struct {
	Workspace string
	Caller    execution.LaunchContext
	Profiles  lifecycle.HarnessProfilePort
	Registry  Registry
	Data      *store.Store
	Hosts     HostProbe
	Warnings  io.Writer
}

func exists(file string) bool { _, err := os.Stat(file); return err == nil }
func (c Checks) Profile(ctx context.Context, provider string) (bool, error) {
	if c.Profiles == nil || c.Registry == nil {
		return false, errors.New("canonical Harness profile/client registry required")
	}
	if _, err := c.Profiles.HarnessOptions(ctx, provider); err != nil {
		return false, err
	}
	if provider == "" {
		provider = "codex"
	}
	command, err := c.Registry.Command(ctx, provider)
	if err != nil {
		return false, err
	}
	if command == "" {
		return false, fmt.Errorf("canonical client command missing for %s", provider)
	}
	_, err = clients.Lookup(command, c.Caller.Env)
	return err == nil, nil
}
func (c Checks) DryRun(ctx context.Context, o harness.Options) (map[string]any, error) {
	ready, err := c.Profile(ctx, o.Provider)
	if err != nil {
		return nil, err
	}
	roots, files, err := c.Registry.WorkspaceFacts(ctx)
	if err != nil {
		return nil, err
	}
	if len(roots) == 0 || len(files) == 0 {
		return nil, errors.New("canonical workspace skill/MCP registry facts unavailable")
	}
	results := []any{}
	warnings := []string{}
	actions := []string{}
	add := func(ok bool, label, detail, action string) {
		results = append(results, map[string]any{"ok": ok, "label": label, "detail": detail})
		if !ok {
			warnings = append(warnings, label)
			if action != "" {
				actions = append(actions, action)
			}
		}
	}
	command, _ := c.Registry.Command(ctx, o.Provider)
	detail := "found on PATH"
	if !ready {
		detail = command + " command is not available on PATH"
	}
	add(ready, "Provider CLI ("+o.Provider+")", detail, "Install or configure the "+o.Provider+" CLI on PATH")
	count := 0
	for _, root := range roots {
		entries, _ := os.ReadDir(filepath.Join(c.Workspace, root))
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), ".") {
				count++
			}
		}
	}
	detail = "no skill directories found"
	if count > 0 {
		detail = fmt.Sprintf("%d skills found across %s", count, strings.Join(roots, ", "))
	}
	add(count > 0, "Skills indexed", detail, "Run aios workspace-init to populate skill index")
	ok := exists(filepath.Join(c.Workspace, "config/settings.json"))
	detail = "config/settings.json missing (defaults will be used)"
	if ok {
		detail = "config/settings.json present"
	}
	add(ok, "Workspace config", detail, "Create config/settings.json or run aios init")
	if c.Data == nil {
		return nil, errors.New("canonical ContextDB readiness store required")
	}
	entries, _ := os.ReadDir(filepath.Join(c.Data.Root, "sessions"))
	detail = "no prior sessions — fresh start"
	if len(entries) > 0 {
		detail = fmt.Sprintf("%d prior session(s) found", len(entries))
	}
	add(true, "ContextDB", detail, "")
	configs := 0
	browserConfig := false
	for _, file := range files {
		file = filepath.Join(c.Workspace, file)
		if exists(file) {
			configs++
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var config map[string]any
		if json.Unmarshal(raw, &config) != nil {
			continue
		}
		servers, _ := config["mcpServers"].(map[string]any)
		if servers == nil {
			servers, _ = config["servers"].(map[string]any)
		}
		for name := range servers {
			lower := strings.ToLower(name)
			for _, s := range []string{"playwright", "browser", "chrome", "puppeteer"} {
				if strings.Contains(lower, s) {
					browserConfig = true
				}
			}
		}
	}
	detail = "no MCP config found — browser tools unavailable"
	if configs > 0 {
		detail = fmt.Sprintf("%d MCP config(s) found", configs)
	}
	add(configs > 0, "MCP servers", detail, "Add a project MCP config for the target client (e.g. "+strings.Join(files, ", ")+") for browser+tool support")
	keys := []string{}
	for _, key := range []string{"OPENROUTER_API_KEY", "ANTHROPIC_API_KEY", "GOOGLE_API_KEY", "OPENAI_API_KEY", "DEEPSEEK_API_KEY"} {
		if clients.Env(c.Caller.Env, key) != "" {
			keys = append(keys, key)
		}
	}
	detail = "No common provider API keys detected in env — model calls may fail"
	if len(keys) > 0 {
		detail = "At least one provider API key found in env (" + keys[0]
		if len(keys) > 1 {
			detail += fmt.Sprintf(" +%d more", len(keys)-1)
		}
		detail += ")"
	}
	add(len(keys) > 0, "API keys", detail, "Set at least one provider API key in .env or environment")
	parts := []string{}
	if exists(filepath.Join(c.Workspace, "mcp-server/node_modules/playwright")) {
		parts = append(parts, "runtime")
	}
	if exists(filepath.Join(c.Workspace, "config/browser-profiles.json")) {
		parts = append(parts, "profiles")
	}
	if browserConfig {
		parts = append(parts, "config")
	}
	detail = "No browser MCP configuration found — browser automation unavailable"
	if len(parts) == 3 {
		detail = "Browser MCP fully configured (runtime + profiles + config)"
	} else if len(parts) > 0 {
		detail = "Browser MCP partially configured (" + strings.Join(parts, " + ") + ")"
	}
	add(len(parts) > 0, "Browser MCP", detail, "Run aios internal browser install to set up browser MCP")
	plan := false
	entries, _ = os.ReadDir(filepath.Join(c.Workspace, "docs/plans"))
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".md") {
			plan = true
		}
	}
	detail = "no plan found — required for team mode, optional for solo"
	if plan {
		detail = "plan files found in docs/plans/"
	}
	add(plan, "Plan artifact", detail, "Create docs/plans/<date>-<topic>.md for team mode readiness")
	head, _ := os.ReadFile(filepath.Join(c.Workspace, ".git/HEAD"))
	git := strings.TrimSpace(string(head)) != ""
	detail = "not a git repo — worktree isolation unavailable"
	if git {
		detail = "git repo detected"
	}
	add(git, "Git repository", detail, "Initialize git repo for worktree isolation support")
	if o.Worktree && git {
		raw, _ := os.ReadFile(filepath.Join(c.Workspace, ".gitignore"))
		blocked := false
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, ".aios") || strings.Contains(line, "context-db") {
				blocked = true
			}
		}
		detail = ".aios/ is tracked — ContextDB available in worktree"
		if blocked {
			detail = ".aios/ is gitignored — ContextDB will be unavailable in worktree"
		}
		add(!blocked, "Worktree ContextDB", detail, "Remove .aios/ from .gitignore or run without --worktree for ContextDB access")
	}
	verdict := "ready"
	if !ready {
		verdict = "blocked"
	} else if len(warnings) > 0 {
		verdict = "warning"
	}
	if !ready {
		actions = []string{"Install or configure the " + o.Provider + " CLI on PATH"}
	}
	if len(actions) == 0 {
		actions = append(actions, "All checks passed — ready to run: aios harness run --objective \"...\"")
	}
	return map[string]any{"verdict": verdict, "results": results, "nextActions": actions, "sessionId": o.Session, "provider": o.Provider, "objective": o.Objective}, nil
}

// Loop returns blocking observations only. Source's missing/corrupt ContextDB
// and absent non-worktree git are warnings; neither becomes fabricated readiness.
func (c Checks) Loop(ctx context.Context, in lifecycle.TurnInput) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reasons := []string{}
	warnings := []string{}
	index := filepath.Join(c.Workspace, ".aios", "context-db", "index.json")
	if !exists(index) {
		warnings = append(warnings, "ContextDB index.json not found; session events/checkpoints will not persist.")
	} else if raw, err := os.ReadFile(index); err != nil || !json.Valid(raw) {
		warnings = append(warnings, "ContextDB index.json exists but is not valid JSON.")
	}
	if tree, ok := in.Summary["worktree"].(map[string]any); ok && tree["enabled"] == true && !exists(filepath.Join(c.Workspace, ".git")) {
		reasons = append(reasons, "Worktree mode requires a git repository at rootDir.")
	} else if !exists(filepath.Join(c.Workspace, ".git")) {
		warnings = append(warnings, "Not a git repository; changed-files tracking will be limited.")
	}
	if in.Provider == "" && clients.Env(c.Caller.Env, "AIOS_MODEL_ROUTER") == "" {
		warnings = append(warnings, "No provider specified and AIOS_MODEL_ROUTER not set; model execution may fail.")
	}
	if in.Resume && in.Session != "" && !exists(filepath.Join(c.Workspace, ".aios", "context-db", "sessions", in.Session)) {
		warnings = append(warnings, "Session "+in.Session+" not found in ContextDB; starting fresh.")
	}
	if c.Warnings != nil {
		for _, warning := range warnings {
			if _, err := fmt.Fprintln(c.Warnings, "[dry-run] readiness warning: "+warning); err != nil {
				return nil, err
			}
		}
	}
	if in.Profile == "unattended" {
		if c.Hosts == nil {
			return nil, errors.New("canonical registered-host readiness probe required for unattended Harness")
		}
		registered, ok, detail, err := c.Hosts.Probe(ctx, in.Provider)
		if err != nil {
			return nil, err
		}
		if registered && !ok {
			reasons = append(reasons, detail)
		}
	}
	return reasons, nil
}
