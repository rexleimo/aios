package turn

import (
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/registry"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var RuntimeIDs = registry.RuntimeIDs()

func Member(value string, values []string) bool {
	for _, item := range values {
		if value == item {
			return true
		}
	}
	return false
}
func NormalizeStatus(value string) string {
	value = strings.ToLower(text16.TrimSpace(value))
	if value == "" {
		return "running"
	}
	if Member(value, []string{"completed", "complete", "success", "succeeded"}) {
		return "done"
	}
	if Member(value, []string{"failed", "failure", "error"}) {
		return "blocked"
	}
	return value
}
func Defaults() Options {
	return Options{ExtraArgs: []string{}, CheckpointStatus: "running", MaxLogChars: "8000", Route: "auto", RouteExecute: "live", TeamProvider: "auto", TeamWorkers: "3", HarnessProvider: "auto", HarnessMaxIterations: "8", Blueprint: "feature", Bootstrap: true, Checkpoint: true, Continuity: true}
}

type ParseError struct{ Diagnostic string }

func (e *ParseError) Error() string { return "Missing required --agent" }
func (e *ParseError) Diagnostics() string {
	names := map[string]string{"--agent": "name", "--workspace": "path", "--project": "name", "--goal": "text", "--session": "id", "--prompt": "text", "--status": "state", "--checkpoint-status": "state", "--max-log-chars": "n", "--route": "mode", "--route-execute": "mode", "--team-provider": "name", "--team-workers": "n", "--harness-provider": "name", "--harness-max-iterations": "n", "--blueprint": "name"}
	return fmt.Sprintf("error: option '%s <%s>' argument missing%c", e.Diagnostic, names[e.Diagnostic], 10)
}
func Parse(args []string) (Options, error) {
	o := Defaults()
	removed := map[string]string{"--limit": "--limit has been removed from ctx-agent prompt execution; context packets are no longer injected.", "--context-mode": "--context-mode has been removed; ctx-agent no longer injects ContextDB packets into prompts.", "--startup-mode": "--startup-mode has been removed; interactive startup always shows a local unfinished-task summary and never injects prompts."}
	for _, arg := range args {
		if text, ok := removed[strings.SplitN(arg, "=", 2)[0]]; ok {
			return o, fmt.Errorf("%s", text)
		}
	}
	if len(args) == 0 || Member(args[0], []string{"--help", "-h", "help"}) {
		o.Help = true
		return o, Validate(&o)
	}
	var status, checkpoint string
	values := map[string]*string{"--agent": &o.Agent, "--workspace": &o.Workspace, "--project": &o.Project, "--goal": &o.Goal, "--session": &o.Session, "--prompt": &o.Prompt, "--status": &status, "--checkpoint-status": &checkpoint, "--max-log-chars": &o.MaxLogChars, "--route": &o.Route, "--route-execute": &o.RouteExecute, "--team-provider": &o.TeamProvider, "--team-workers": &o.TeamWorkers, "--harness-provider": &o.HarnessProvider, "--harness-max-iterations": &o.HarnessMaxIterations, "--blueprint": &o.Blueprint}
	var residual []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			o.ExtraArgs = append([]string{}, args[i+1:]...)
			residual = append(residual, args[i+1:]...)
			break
		}
		parts := strings.SplitN(arg, "=", 2)
		flag := parts[0]
		if target, ok := values[flag]; ok {
			value := ""
			if len(parts) == 2 {
				value = parts[1]
			} else if i+1 < len(args) {
				i++
				value = args[i]
			} else {
				fresh := Defaults()
				fresh.Help = true
				return fresh, &ParseError{Diagnostic: flag}
			}
			*target = value
			if flag == "--checkpoint-status" {
				o.SaveGuard = true
			}
			continue
		}
		if len(parts) == 1 {
			switch flag {
			case "--save-guard":
				o.SaveGuard = true
			case "--no-bootstrap":
				o.Bootstrap = false
			case "--no-checkpoint":
				o.Checkpoint = false
			case "--no-continuity-summary":
				o.Continuity = false
			case "--continuity-summary":
				o.Continuity = true
			case "--dry-run":
				o.DryRun = true
			default:
				residual = append(residual, arg)
			}
		}
	}
	hasPosition := false
	hasHelp := false
	for _, arg := range residual {
		if arg != "" && !strings.HasPrefix(arg, "-") {
			hasPosition = true
		}
		if arg == "--help" || arg == "-h" {
			hasHelp = true
		}
	}
	if hasPosition && hasHelp {
		fresh := Defaults()
		fresh.Help = true
		return fresh, Validate(&fresh)
	}
	if checkpoint != "" {
		o.CheckpointStatus = checkpoint
	} else {
		o.CheckpointStatus = status
	}
	defaults := Defaults()
	for _, x := range []struct {
		value    *string
		fallback string
	}{{&o.MaxLogChars, defaults.MaxLogChars}, {&o.Route, defaults.Route}, {&o.RouteExecute, defaults.RouteExecute}, {&o.TeamProvider, defaults.TeamProvider}, {&o.TeamWorkers, defaults.TeamWorkers}, {&o.HarnessProvider, defaults.HarnessProvider}, {&o.HarnessMaxIterations, defaults.HarnessMaxIterations}, {&o.Blueprint, defaults.Blueprint}} {
		if *x.value == "" {
			*x.value = x.fallback
		}
	}
	return o, Validate(&o)
}
func Validate(o *Options) error {
	if o.Agent == "" {
		return fmt.Errorf("Missing required --agent")
	}
	if !Member(o.Agent, RuntimeIDs) {
		return fmt.Errorf("--agent must be one of: %s", strings.Join(RuntimeIDs, ", "))
	}
	o.CheckpointStatus = NormalizeStatus(o.CheckpointStatus)
	if !Member(o.CheckpointStatus, []string{"running", "blocked", "done"}) {
		return fmt.Errorf("--status must be one of: running, blocked, done")
	}
	if !regexp.MustCompile(`^\d+$`).MatchString(o.MaxLogChars) {
		return fmt.Errorf("--max-log-chars must be a non-negative integer")
	}
	for _, spec := range []struct {
		value   *string
		flag    string
		choices []string
	}{
		{&o.Route, "--route", []string{"auto", "single", "team", "subagent", "harness"}},
		{&o.RouteExecute, "--route-execute", []string{"dry-run", "live"}},
		{&o.TeamProvider, "--team-provider", []string{"auto", "codex", "claude", "gemini", "opencode", "grok", "zcode", "pi", "qoder"}},
		{&o.HarnessProvider, "--harness-provider", []string{"auto", "codex", "claude", "gemini", "opencode", "hermes", "grok", "workbuddy", "pi", "zcode", "qoder"}},
		{&o.Blueprint, "--blueprint", []string{"feature", "bugfix", "refactor", "security"}},
	} {
		*spec.value = strings.ToLower(text16.TrimSpace(*spec.value))
		if !Member(*spec.value, spec.choices) {
			return fmt.Errorf("%s must be one of: %s", spec.flag, strings.Join(spec.choices, ", "))
		}
	}
	for _, spec := range []struct {
		value *string
		flag  string
	}{{&o.TeamWorkers, "--team-workers"}, {&o.HarnessMaxIterations, "--harness-max-iterations"}} {
		n, err := positiveText(*spec.value)
		if err != nil {
			return fmt.Errorf("%s must be a positive integer", spec.flag)
		}
		*spec.value = n
	}
	return nil
}
func Positive(value string) (int, error) {
	m := regexp.MustCompile(`^[+-]?\d+`).FindString(text16.TrimSpace(value))
	n, err := strconv.Atoi(m)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("not positive")
	}
	return n, nil
}
func Bool(value string, fallback bool) bool {
	switch strings.ToLower(text16.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return fallback
}
func positiveText(value string) (string, error) {
	s := regexp.MustCompile("^[+-]?[0-9]+").FindString(text16.TrimSpace(value))
	n, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsInf(n, 0) || n <= 0 {
		return "", fmt.Errorf("not positive")
	}
	return j.Num(n).JSString(), nil
}
