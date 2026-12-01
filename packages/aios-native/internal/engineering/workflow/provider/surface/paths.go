// Package surface preserves the AIOS-owned legacy workflow projection lifecycle.
package surface

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Home                           string
	Env                            map[string]string
	DryRun, AdoptLegacySuperpowers bool
}
type home struct{ client, path string }
type paths struct {
	aios, agents, source, ledger string
	homes                        []home
}

func environment() map[string]string {
	out := map[string]string{}
	for _, pair := range os.Environ() {
		key, value, ok := strings.Cut(pair, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}
func resolve(config Config) paths {
	if config.Env == nil {
		config.Env = environment()
	}
	if config.Home == "" {
		config.Home, _ = os.UserHomeDir()
	}
	normalize := func(raw, fallback string) string {
		if raw == "~" {
			raw = config.Home
		} else if strings.HasPrefix(raw, "~/") {
			raw = filepath.Join(config.Home, raw[2:])
		}
		if raw != "" && filepath.IsAbs(raw) {
			return raw
		}
		return fallback
	}
	xdg := config.Env["XDG_CONFIG_HOME"]
	if !filepath.IsAbs(xdg) {
		xdg = filepath.Join(config.Home, ".config")
	}
	rows := []struct{ client, key, suffix string }{{"codex", "CODEX_HOME", ".codex"}, {"claude", "CLAUDE_HOME", ".claude"}, {"gemini", "GEMINI_HOME", ".gemini"}, {"opencode", "OPENCODE_HOME", ""}, {"hermes", "HERMES_HOME", ".hermes"}, {"grok", "GROK_HOME", ".grok"}, {"workbuddy", "WORKBUDDY_HOME", ".workbuddy"}, {"pi", "PI_CODING_AGENT_DIR", ".pi/agent"}, {"zcode", "ZCODE_HOME", ".zcode"}, {"qoder", "QODER_HOME", ".qoder"}}
	out := paths{agents: normalize(config.Env["AGENTS_HOME"], filepath.Join(config.Home, ".agents")), aios: config.Env["AIOS_HOME"]}
	if !filepath.IsAbs(out.aios) {
		out.aios = filepath.Join(config.Home, ".aios")
	}
	for _, row := range rows {
		fallback := filepath.Join(config.Home, row.suffix)
		if row.client == "opencode" {
			fallback = filepath.Join(xdg, "opencode")
		}
		if row.client == "qoder" {
			for _, candidate := range []string{".qoder-cn", ".qoder"} {
				found := false
				for _, marker := range []string{".qoder-app-status.json", "entry/qodercn.cmd", "plugins/installed_plugins_v2.json"} {
					if exists(filepath.Join(config.Home, candidate, marker)) {
						found = true
						break
					}
				}
				if found {
					fallback = filepath.Join(config.Home, candidate)
					break
				}
			}
		}
		out.homes = append(out.homes, home{row.client, normalize(config.Env[row.key], fallback)})
	}
	out.source = filepath.Join(out.homes[0].path, "superpowers")
	out.ledger = filepath.Join(out.aios, "workflow-surfaces", "rex-workflow-projections.json")
	return out
}
func exists(path string) bool { _, err := os.Stat(path); return err == nil }
func inside(parent, target string) bool {
	relative, err := filepath.Rel(parent, target)
	return err == nil && !filepath.IsAbs(relative) && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
func report(status string) j.Value {
	return p.Object("kind", "aios.rex-workflow-surface-reconciliation.v1", "status", status, "removed", j.Arr(), "conflicts", j.Arr())
}
func conflict(target, reason string, inspection bool) j.Value {
	status := "legacy-workflow-conflict"
	if inspection {
		status = "inspection-failed"
	}
	v := report(status)
	v.Set("conflicts", j.Arr(p.Object("path", target, "reason", reason)))
	return v
}
func removed(target string, dry bool) j.Value {
	status := "removed"
	if dry {
		status = "would-remove"
	}
	v := report(status)
	v.Set("removed", j.Arr(j.Str(target)))
	return v
}
func combine(reports []j.Value, conflicts []j.Value) j.Value {
	out := report("already-converged")
	status := "already-converged"
	for _, v := range reports {
		for _, key := range []string{"removed", "conflicts", "retired", "inert"} {
			if len(p.List(v.Get(key))) == 0 {
				continue
			}
			items := j.Arr(append(p.List(out.Get(key)), p.List(v.Get(key))...)...)
			out.Set(key, items)
		}
		if p.S(v.Get("status")) == "inspection-failed" {
			status = "inspection-failed"
		} else if p.S(v.Get("status")) == "would-remove" && status != "inspection-failed" {
			status = "would-remove"
		}
	}
	out.Set("conflicts", j.Arr(append(p.List(out.Get("conflicts")), conflicts...)...))
	for _, c := range conflicts {
		if strings.HasSuffix(p.S(c.Get("reason")), "inspection-failed") {
			status = "inspection-failed"
		}
	}
	if status != "inspection-failed" {
		if len(p.List(out.Get("conflicts"))) > 0 {
			status = "legacy-workflow-conflict"
		} else if status != "would-remove" && (len(p.List(out.Get("removed"))) > 0 || len(p.List(out.Get("retired"))) > 0) {
			status = "removed"
		}
	}
	out.Set("status", j.Str(status))
	return out
}
