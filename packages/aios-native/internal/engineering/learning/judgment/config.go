package judgment

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Value = c.Value
type Options struct {
	ConfigPath, HomeDir, CWD string
	Env                      map[string]string
	HomeDirSet               bool
}
type Loaded struct {
	Path     string
	Exists   bool
	Config   Value
	Warnings []string
}

const ConfigDirectory = "judgment"
const ConfigFilename = "config.json"

var overrideKeys = []string{"enabled", "model", "actFloor", "confirmFloor", "maxCallsPerSession", "maxInputChars", "timeoutMs", "onJudgmentError"}

func OverrideKeys() Value { return c.V(overrideKeys) }

func Trim(s string) string  { return text16.TrimSpace(s) }
func nonempty(v Value) bool { return v.Kind == j.String && Trim(v.Text) != "" }
func DefaultVendorConfig() Value {
	return c.O("enabled", false, "model", "jev-latest", "actFloor", .8, "confirmFloor", .5, "maxCallsPerSession", 20, "maxInputChars", 20000, "timeoutMs", 10000, "onJudgmentError", "hold")
}
func DefaultConfig() Value {
	return c.O("schemaVersion", 1, "vendors", c.O("typesafe", DefaultVendorConfig()))
}
func (o Options) Environment(k string) string {
	if o.Env != nil {
		return o.Env[k]
	}
	return os.Getenv(k)
}
func (o Options) ResolvePath() string {
	if o.ConfigPath != "" {
		return o.ConfigPath
	}
	if p := Trim(o.Environment("AIOS_JUDGMENT_CONFIG")); p != "" {
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		cwd := o.CWD
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		return filepath.Join(cwd, p)
	}
	home := o.HomeDir
	if home == "" && !o.HomeDirSet {
		home, _ = os.UserHomeDir()
	}
	state := Trim(o.Environment("AIOS_HOME"))
	if !filepath.IsAbs(state) {
		state = filepath.Join(home, ".aios")
	}
	return filepath.Join(state, ConfigDirectory, ConfigFilename)
}
func ValidateVendorConfig(raw Value) (Value, []string) {
	errors := []string{}
	if raw.Kind != j.Object {
		return c.V(nil), []string{"vendor entry must be an object"}
	}
	if raw.Get("enabled").Kind != j.Boolean {
		errors = append(errors, "enabled must be a boolean")
	}
	if !nonempty(raw.Get("model")) {
		errors = append(errors, "model must be a non-empty string")
	}
	for _, k := range []string{"actFloor", "confirmFloor"} {
		if !c.Unit(raw.Get(k)) {
			errors = append(errors, k+" must be a number in [0, 1]")
		}
	}
	if c.Unit(raw.Get("actFloor")) && c.Unit(raw.Get("confirmFloor")) && raw.Get("confirmFloor").Num > raw.Get("actFloor").Num {
		errors = append(errors, "confirmFloor must be <= actFloor")
	}
	for _, k := range []string{"maxCallsPerSession", "maxInputChars", "timeoutMs"} {
		v := raw.Get(k)
		if !c.Integer(v) || v.Num <= 0 {
			errors = append(errors, k+" must be a positive integer")
		}
	}
	onError := raw.Get("onJudgmentError")
	if onError.Kind == j.Undefined {
		onError = c.V("hold")
	}
	if onError.Kind != j.String || !c.Contains([]string{"hold", "allow"}, onError.Text) {
		errors = append(errors, "onJudgmentError must be one of: hold, allow")
	}
	if len(errors) > 0 {
		return c.V(nil), errors
	}
	v := c.O()
	for _, k := range overrideKeys {
		v.Set(k, raw.Get(k))
	}
	v.Set("model", c.V(Trim(raw.Get("model").Text)))
	v.Set("onJudgmentError", onError)
	return v, errors
}
func ReadConfig(o Options) Loaded {
	r := Loaded{Path: o.ResolvePath(), Config: DefaultConfig(), Warnings: []string{}}
	b, e := os.ReadFile(r.Path)
	if os.IsNotExist(e) {
		return r
	}
	r.Exists = true
	var parsed Value
	if e == nil {
		parsed, e = c.Parse(b)
	}
	if e != nil {
		r.Warnings = append(r.Warnings, fmt.Sprintf("judgment config is not valid JSON (%s); treating every vendor as disabled", e))
		return r
	}
	if parsed.Kind != j.Object {
		r.Warnings = append(r.Warnings, "judgment config must be a JSON object; treating every vendor as disabled")
		return r
	}
	version := parsed.Get("schemaVersion")
	if version.Kind != j.Undefined && (version.Kind != j.Number || version.Num != 1) {
		r.Warnings = append(r.Warnings, "unknown schemaVersion "+version.JSString()+"; expected 1")
	}
	vendors := r.Config.Get("vendors")
	raw := parsed.Get("vendors")
	if raw.Kind == j.Object {
		for _, k := range raw.Keys() {
			v, errors := ValidateVendorConfig(raw.Get(k))
			if len(errors) > 0 {
				r.Warnings = append(r.Warnings, fmt.Sprintf("ignoring invalid vendor config %q: %s", k, strings.Join(errors, "; ")))
				continue
			}
			vendors.Set(k, v)
		}
	}
	r.Config.Set("vendors", vendors)
	return r
}
func WriteConfig(config Value, o Options) (string, error) {
	p := o.ResolvePath()
	if config.Kind == j.Undefined {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return p, err
		}
		return p, os.WriteFile(p, []byte("undefined\n"), 0644)
	}
	return p, c.Write(p, config)
}
func VendorConfig(config Value, vendor string) Value {
	if config.Get("vendors").Kind != j.Object {
		return DefaultVendorConfig()
	}
	v, e := ValidateVendorConfig(config.Get("vendors").Get(vendor))
	if len(e) > 0 {
		return DefaultVendorConfig()
	}
	return v
}
func ApplyOverride(config Value, vendor string, overrides Value) (Value, error) {
	next := VendorConfig(config, vendor)
	if overrides.Kind == j.Null {
		return Value{}, c.PropertyAccessError(overrides, "enabled")
	}
	for _, k := range overrideKeys {
		if v := overrides.Get(k); v.Kind != j.Undefined {
			next.Set(k, v)
		}
	}
	checked, errors := ValidateVendorConfig(next)
	if len(errors) > 0 {
		return Value{}, c.Fail("invalid-config", fmt.Sprintf("invalid judgment config for %q: %s", vendor, strings.Join(errors, "; ")))
	}
	vendors := c.O()
	if config.Get("vendors").Kind == j.Object {
		vendors = c.Spread(config.Get("vendors"))
	}
	vendors.Set(vendor, checked)
	return c.Spread(config, c.O("schemaVersion", 1, "vendors", vendors)), nil
}
