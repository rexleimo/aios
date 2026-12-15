// Package lifecycle owns component progress and separates planning from effects.
package lifecycle

import (
	"fmt"
	"strings"
)

var ComponentOrder = []string{"browser", "shell", "skills", "native", "agents"}

type Options struct {
	Components              []string `json:"components"`
	Client                  string   `json:"client"`
	Scope                   string   `json:"scope"`
	WrapMode                string   `json:"wrapMode"`
	InstallMode             string   `json:"installMode"`
	Skills                  []string `json:"skills"`
	TokenProfile            string   `json:"tokenProfile"`
	RexProjectionMode       string   `json:"rexProjectionMode,omitempty"`
	DryRun                  bool     `json:"dryRun"`
	Yes                     bool     `json:"yes"`
	Retry                   bool     `json:"retry"`
	Force                   bool     `json:"force"`
	SkipDoctor              bool     `json:"skipDoctor"`
	SkipPlaywrightInstall   bool     `json:"skipPlaywrightInstall"`
	AdoptLegacySuperpowers  bool     `json:"adoptLegacySuperpowers"`
	ApplyClientCostSettings bool     `json:"applyClientCostSettings"`
}

func Normalize(raw Options, uninstall bool) (Options, error) {
	o := raw
	if o.Skills == nil {
		o.Skills = []string{}
	}
	if len(o.Components) == 0 {
		o.Components = []string{"browser", "shell", "skills", "native"}
		if uninstall {
			o.Components = []string{"shell", "skills"}
		}
	}
	seen := map[string]bool{}
	normalized := []string{}
	for _, item := range o.Components {
		for _, part := range strings.Split(item, ",") {
			part = strings.ToLower(strings.TrimSpace(part))
			if part == "" {
				continue
			}
			if part == "all" {
				normalized = []string{"all"}
				seen = nil
				break
			}
			if !contains(ComponentOrder, part) {
				return o, fmt.Errorf("Unsupported component: %s. Allowed: browser, shell, skills, native, agents (or all)", part)
			}
			if !seen[part] {
				seen[part] = true
				normalized = append(normalized, part)
			}
		}
		if seen == nil {
			break
		}
	}
	if len(normalized) > 0 {
		o.Components = normalized
	}
	for _, field := range []struct {
		ptr             *string
		fallback, label string
		allowed         []string
	}{
		{&o.Client, "all", "--client", []string{"all", "codex", "claude", "gemini", "opencode", "hermes", "grok", "workbuddy", "pi", "zcode", "qoder"}},
		{&o.Scope, "global", "--scope", []string{"global", "project"}},
		{&o.WrapMode, "opt-in", "--mode", []string{"all", "repo-only", "opt-in", "off"}},
		{&o.InstallMode, "copy", "--install-mode", []string{"copy", "link"}},
		{&o.TokenProfile, "balanced", "--token-profile", []string{"minimal", "balanced", "full"}},
	} {
		if *field.ptr == "" {
			*field.ptr = field.fallback
		}
		*field.ptr = strings.ToLower(strings.TrimSpace(*field.ptr))
		if !contains(field.allowed, *field.ptr) {
			return o, fmt.Errorf("%s must be one of: %s", field.label, strings.Join(field.allowed, ", "))
		}
	}
	if trimmed := strings.ToLower(strings.TrimSpace(o.RexProjectionMode)); trimmed != "" {
		if !contains([]string{"entry-only", "full", "auto"}, trimmed) {
			return o, fmt.Errorf("--rex-projection-mode must be one of: entry-only, full, auto")
		}
		o.RexProjectionMode = trimmed
	}
	return o, nil
}
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func selected(values []string, value string) bool {
	return contains(values, "all") || contains(values, value)
}

type Plan struct {
	Command string   `json:"command"`
	Options Options  `json:"options"`
	Pending []string `json:"pending"`
	Preview string   `json:"preview"`
}

func buildPreview(command string, o Options) string {
	args := []string{"aios " + command + " --components", strings.Join(o.Components, ","), "--mode", o.WrapMode, "--client", o.Client, "--scope", o.Scope, "--install-mode", o.InstallMode, "--token-profile", o.TokenProfile}
	defaultRexMode := "entry-only"
	if command == "update" {
		defaultRexMode = "auto"
	}
	if o.RexProjectionMode != "" && o.RexProjectionMode != defaultRexMode {
		args = append(args, "--rex-projection-mode", o.RexProjectionMode)
	}
	for _, flag := range []struct {
		enabled bool
		name    string
	}{{o.DryRun, "--dry-run"}, {o.Yes, "--yes"}, {o.Retry, "--retry"}, {o.Force, "--force"}, {o.SkipDoctor, "--skip-doctor"}, {o.SkipPlaywrightInstall, "--skip-playwright-install"}, {o.AdoptLegacySuperpowers, "--adopt-legacy-superpowers"}, {o.ApplyClientCostSettings, "--apply-client-cost-settings"}} {
		if flag.enabled {
			args = append(args, flag.name)
		}
	}
	if len(o.Skills) > 0 {
		args = append(args, "--skills", strings.Join(o.Skills, ","))
	}
	return strings.Join(args, " ")
}

func PlanSetup(raw Options, completed []string) (Plan, error) {
	o, err := Normalize(raw, false)
	if err != nil {
		return Plan{}, err
	}
	pending := []string{}
	for _, c := range ComponentOrder {
		if selected(o.Components, c) && (o.Force || !contains(completed, c)) {
			pending = append(pending, c)
		}
	}
	return Plan{Command: "setup", Options: o, Pending: pending, Preview: buildPreview("setup", o)}, nil
}
