// Package privacy implements the lifecycle privacy init operation without a Node CLI.
package privacy

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	f "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

const defaults = `{"enabled":true,"mode":"regex","protectPatterns":["**/.env","**/.env.*","**/*secret*","**/*token*","**/*password*","**/*credential*","**/*config*","**/*settings*","**/*.pem","**/*.key","**/*.p12","**/.claude/*.json","**/.codex/*.toml","**/.gemini/*.json","**/.opencode/*.json","**/config/**/*"],"ollama":{"enabled":false,"endpoint":"http://127.0.0.1:11434/api/generate","model":"qwen3.5:4b","timeoutMs":12000},"enforcement":{"requiredForSensitiveFiles":true,"blockWhenGuardDisabled":true,"detectSensitiveContent":true}}`

type Service struct {
	Home string
	Env  map[string]string
	Path string
}

func (s Service) file() (string, error) {
	if s.Path != "" {
		return filepath.Abs(s.expand(s.Path))
	}
	if raw := s.Env["REXCIL_PRIVACY_CONFIG"]; strings.TrimSpace(raw) != "" {
		return filepath.Abs(s.expand(raw))
	}
	home := s.Home
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return "", err
		}
	}
	base := s.expand(s.Env["REXCIL_HOME"])
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".rexcil")
	}
	return filepath.Join(base, "privacy-guard.json"), nil
}
func (s Service) expand(raw string) string {
	if raw == "~" {
		return s.Home
	}
	if strings.HasPrefix(raw, "~/") {
		return filepath.Join(s.Home, raw[2:])
	}
	return raw
}
func merge(base, overlay *v.Value) *v.Value {
	out := base.Clone()
	if overlay == nil || overlay.Kind != v.Object {
		return out
	}
	for _, key := range overlay.Keys() {
		value := overlay.Get(key)
		if value.Kind == v.Object && out.Get(key) != nil && out.Get(key).Kind == v.Object {
			out.Set(key, merge(out.Get(key), value))
		} else {
			out.Set(key, value.Clone())
		}
	}
	return out
}
func sanitize(raw *v.Value) *v.Value {
	base, _ := v.Parse([]byte(defaults))
	out := merge(base, raw)
	out.Set("enabled", v.NewBool(out.Get("enabled").Truthy()))
	mode := out.Get("mode").CoerceString()
	if mode != "regex" && mode != "hybrid" && mode != "ollama" {
		out.Set("mode", base.Get("mode").Clone())
	}
	patterns := out.Get("protectPatterns")
	if patterns == nil || patterns.Kind != v.Array {
		out.Set("protectPatterns", base.Get("protectPatterns").Clone())
	} else {
		items := v.NewArray()
		for _, item := range patterns.Items {
			if text := strings.TrimSpace(item.CoerceString()); text != "" {
				items.Items = append(items.Items, v.NewString(text))
			}
		}
		out.Set("protectPatterns", items)
	}
	for _, name := range []string{"ollama", "enforcement"} {
		if out.Get(name) == nil || out.Get(name).Kind != v.Object {
			out.Set(name, base.Get(name).Clone())
		}
	}
	ollama := out.Get("ollama")
	ollama.Set("enabled", v.NewBool(ollama.Get("enabled").Truthy()))
	for _, key := range []string{"endpoint", "model"} {
		value := ollama.Get(key)
		if !value.Truthy() {
			value = base.Get("ollama").Get(key)
		}
		ollama.Set(key, v.NewString(strings.TrimSpace(value.CoerceString())))
	}
	value := ollama.Get("timeoutMs")
	n, err := strconv.ParseFloat(strings.TrimSpace(value.CoerceString()), 64)
	if err != nil {
		n = math.NaN()
	}
	if value != nil && value.Kind == v.Boolean {
		n = 0
		if value.Bool {
			n = 1
		}
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		n = 12000
	}
	ollama.Set("timeoutMs", v.NewNumber(math.Trunc(n)))
	for _, key := range []string{"requiredForSensitiveFiles", "blockWhenGuardDisabled", "detectSensitiveContent"} {
		out.Get("enforcement").Set(key, v.NewBool(out.Get("enforcement").Get(key).Truthy()))
	}
	return out
}
func (s Service) Install(ctx context.Context, o l.Options) error {
	if o.DryRun {
		return nil
	}
	file, err := s.file()
	if err != nil {
		return err
	}
	store := f.ProjectionStore{}
	snapshot, err := store.Snapshot(ctx, file)
	if err != nil {
		return err
	}
	var current *v.Value
	if snapshot.Exists {
		current, err = v.Parse(snapshot.Raw)
		if err != nil {
			return fmt.Errorf("Invalid JSON in %s: %w", file, err)
		}
	}
	config := sanitize(current)
	config.Set("enabled", v.NewBool(true))
	raw, err := config.Encode("  ", false)
	if err != nil {
		return err
	}
	return store.Write(ctx, file, append(raw, '\n'))
}
func (s Service) Doctor(ctx context.Context, _ l.Options) error {
	file, err := s.file()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	_, err = v.Parse(raw)
	return err
}

// Source uninstall never removes privacy configuration: it is user state.
// This method must not be bound to a normal top-level uninstall component.
