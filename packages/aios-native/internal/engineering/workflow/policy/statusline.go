package policy

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func Statusline(active j.Value) string {
	home, _ := os.UserHomeDir()
	mode := ReadCaveman(p.Object("CLAUDE_CONFIG_DIR", os.Getenv("CLAUDE_CONFIG_DIR")), home)
	return ComposeStatusline(j.Str(mode), active, p.Progress(active))
}
func CavemanFlag(env j.Value, home string) string {
	config := p.S(env.Get("CLAUDE_CONFIG_DIR"))
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".claude")
	}
	return filepath.Join(config, ".caveman-active")
}
func CavemanMode(raw string) string {
	units := text16.Units(raw)
	if len(units) > 64 {
		units = units[:64]
	}
	return strings.ToLower(regexp.MustCompile(`[^a-zA-Z0-9-]`).ReplaceAllString(text16.FromUnits(units), ""))
}
func ReadCaveman(env j.Value, home string) string {
	filename := CavemanFlag(env, home)
	stat, err := os.Lstat(filename)
	if err != nil || stat.Mode()&os.ModeSymlink != 0 {
		return ""
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		return ""
	}
	return CavemanMode(string(raw))
}
func CavemanBadge(mode j.Value) string {
	value := text16.RootLower(p.Trim(p.Or(mode, "")))
	if value == "off" || !p.Includes("lite|full|ultra|wenyan-lite|wenyan|wenyan-full|wenyan-ultra|commit|review|compress", value) {
		return ""
	}
	label := "CAVEMAN:" + strings.ToUpper(value)
	if value == "full" {
		label = "CAVEMAN"
	}
	return "\x1b[38;5;172m[" + label + "]\x1b[0m"
}
func ComposeStatusline(mode, active, progress j.Value) string {
	parts := []string{}
	if badge := CavemanBadge(mode); badge != "" {
		parts = append(parts, badge)
	}
	if !active.Truthy() {
		parts = append(parts, "no active plan")
	} else {
		counts := ""
		total := progress.Get("tasksTotal")
		if total.Kind == j.Number && !math.IsNaN(total.Num) && !math.IsInf(total.Num, 0) && total.Num > 0 {
			counts = " " + progress.Get("tasksDone").JSString() + "/" + progress.Get("tasksTotal").JSString()
		}
		names := regexp.MustCompile(`[/\\]`).Split(p.S(p.Or(active.Get("relativePath"), "")), -1)
		name := names[len(names)-1]
		if name == "" {
			name = "plan"
		}
		parts = append(parts, "plan "+p.S(p.Or(active.Get("status"), "unknown"))+" "+name+counts)
	}
	return strings.Join(parts, " · ")
}
