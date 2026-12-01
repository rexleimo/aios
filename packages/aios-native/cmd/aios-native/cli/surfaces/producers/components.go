// Package producers binds lifecycle component identities to their concrete owners.
// Ordering, progress commits, browser warnings and adjacency belong exclusively
// to lifecycle.Service; this adapter never keeps another completion registry.
package producers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	initialization "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"

	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/privacy"
	s "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

// Component is structurally implemented by an admitted owner or its adapter.
// Neither operation success nor a rendered business verdict is an input.
type Component interface {
	Install(context.Context, l.Options) error
	Doctor(context.Context, l.Options) error
	Uninstall(context.Context, l.Options) error
}

// ProjectionSource must read the admitted canonical source tree. This is not a
// caller-supplied success result: the projection application still renders,
// checks ownership, captures snapshots, writes and compensates actual files.
type ProjectionSource interface {
	Plan(context.Context, l.Options, string) ([]projections.ClientProjection, error)
	Inspect(context.Context, l.Options) error
}
type NativeProjection struct {
	Source      ProjectionSource
	Application *projections.Service
}

func (n NativeProjection) apply(ctx context.Context, o l.Options, mode string) error {
	if o.DryRun {
		return nil
	}
	if n.Source == nil || n.Application == nil {
		return fmt.Errorf("canonical native projection source/application owner unavailable")
	}
	plans, err := n.Source.Plan(ctx, o, mode)
	if err != nil {
		return err
	}
	return n.Application.ApplyClientProjections(ctx, plans)
}
func (n NativeProjection) Install(ctx context.Context, o l.Options) error {
	return n.apply(ctx, o, "install")
}
func (n NativeProjection) Uninstall(ctx context.Context, o l.Options) error {
	return n.apply(ctx, o, "uninstall")
}
func (n NativeProjection) Doctor(ctx context.Context, o l.Options) error {
	if n.Source == nil {
		return fmt.Errorf("canonical native projection source owner unavailable")
	}
	return n.Source.Inspect(ctx, o)
}

type Installer interface {
	Install(context.Context, l.Options) error
}
type Config struct {
	InstallRoot, ProjectRoot, Home string
	Homes                          map[string]string
	Environment                    map[string]string
	Output                         io.Writer
	Browser, Shell, Native, Agents Component
	RexSkills                      Installer
}
type Components struct {
	config              Config
	skills              s.Service
	privacy             p.Service
	initializationError error
}

func New(c Config) *Components {
	if c.Environment == nil {
		c.Environment = map[string]string{}
		for _, pair := range os.Environ() {
			if key, value, ok := strings.Cut(pair, "="); ok {
				c.Environment[key] = value
			}
		}
	}
	var homeError error
	if c.Home == "" {
		c.Home, homeError = os.UserHomeDir()
	}
	if c.Homes == nil && homeError == nil {
		c.Homes = entry.ClientHomes(entry.Invocation{HomeDir: c.Home, Env: c.Environment})
	}
	return &Components{config: c, skills: s.Service{Root: c.InstallRoot, Project: c.ProjectRoot, Home: c.Home, Homes: c.Homes, Output: c.Output}, privacy: p.Service{Home: c.Home, Env: c.Environment}, initializationError: homeError}
}
func (c *Components) owner(id string) (Component, error) {
	var owner Component
	switch id {
	case "browser":
		owner = c.config.Browser
	case "shell":
		owner = c.config.Shell
	case "skills":
		owner = c.skills
	case "native":
		owner = c.config.Native
	case "agents":
		owner = c.config.Agents
	default:
		return nil, fmt.Errorf("unsupported lifecycle component: %s", id)
	}
	if owner == nil {
		return nil, fmt.Errorf("native %s component owner unavailable", id)
	}
	return owner, nil
}
func (c *Components) Install(ctx context.Context, id string, o l.Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.DryRun {
		return nil
	}
	if c.initializationError != nil {
		return c.initializationError
	}
	switch id {
	case "privacy":
		return c.privacy.Install(ctx, o)
	case "rex-skills":
		if c.config.RexSkills == nil {
			return fmt.Errorf("canonical Rex client projection owner unavailable")
		}
		return c.config.RexSkills.Install(ctx, o)
	}
	owner, err := c.owner(id)
	if err != nil {
		return err
	}
	return owner.Install(ctx, o)
}
func (c *Components) Doctor(ctx context.Context, id string, o l.Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.initializationError != nil {
		return c.initializationError
	}
	if id == "privacy" {
		return c.privacy.Doctor(ctx, o)
	}
	owner, err := c.owner(id)
	if err != nil {
		return err
	}
	return owner.Doctor(ctx, o)
}
func (c *Components) Uninstall(ctx context.Context, id string, o l.Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.DryRun {
		return nil
	}
	if c.initializationError != nil {
		return c.initializationError
	}
	// privacy and rex-skills are install-only adjacent operations in the frozen
	// lifecycle. Never claim their user state was removed by a no-op success.
	owner, err := c.owner(id)
	if err != nil {
		return err
	}
	return owner.Uninstall(ctx, o)
}

var _ l.ComponentPort = (*Components)(nil)

// BrowserRunner is the exact Browser owner contract. Main's outer composition
// binds browsercli.Run; importing that entry here would create a package cycle.
type BrowserRunner func(context.Context, []string, io.Writer) error
type Browser struct {
	Run    BrowserRunner
	Output io.Writer
}
type BrowserDiagnostic struct {
	Operation string
	Report    json.RawMessage
}

func (e *BrowserDiagnostic) Error() string {
	return "native Browser " + e.Operation + " reported errors; canonical diagnostics retained"
}
func (b Browser) invoke(ctx context.Context, operation string, flags ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.Run == nil {
		return fmt.Errorf("canonical Browser lifecycle runner unavailable")
	}
	args := append([]string{operation, "--json"}, flags...)
	var captured bytes.Buffer
	out := io.Writer(&captured)
	if b.Output != nil {
		out = io.MultiWriter(&captured, b.Output)
	}
	if err := b.Run(ctx, args, out); err != nil {
		return err
	}
	// The public entry writes its JSON result last, after any canonical logs.
	raw := bytes.TrimSpace(captured.Bytes())
	if index := bytes.LastIndexByte(raw, '\n'); index >= 0 {
		raw = raw[index+1:]
	}
	if len(raw) == 0 || raw[0] != '{' {
		return fmt.Errorf("native Browser %s did not return a public result object", operation)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("native Browser %s public JSON: %w", operation, err)
	}
	if operation == "doctor" || operation == "mcp-migrate" {
		value, ok := fields["errors"]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("native Browser %s omitted its public error count", operation)
		}
	}
	if operation == "install" {
		if _, ok := fields["migrationResult"]; !ok {
			return fmt.Errorf("native Browser install omitted migration diagnostics")
		}
	}
	var report struct {
		Errors    int `json:"errors"`
		Migration *struct {
			Errors int `json:"errors"`
		} `json:"migrationResult"`
		PiBridge *struct {
			Status string `json:"status"`
		} `json:"piBridge"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return fmt.Errorf("native Browser %s public JSON: %w", operation, err)
	}
	if report.Errors > 0 || report.Migration != nil && report.Migration.Errors > 0 || report.PiBridge != nil && report.PiBridge.Status == "error" {
		return &BrowserDiagnostic{Operation: operation, Report: append(json.RawMessage{}, raw...)}
	}
	return nil
}
func (b Browser) Install(ctx context.Context, o l.Options) error {
	flags := []string{}
	if o.DryRun {
		flags = append(flags, "--dry-run")
	}
	if o.SkipPlaywrightInstall {
		flags = append(flags, "--skip-playwright-install")
	}
	return b.invoke(ctx, "install", flags...)
}
func (b Browser) Doctor(ctx context.Context, o l.Options) error {
	flags := []string{}
	if o.DryRun {
		flags = append(flags, "--dry-run")
	}
	if o.Force {
		flags = append(flags, "--fix")
	}
	return b.invoke(ctx, "doctor", flags...)
}
func (b Browser) Uninstall(context.Context, l.Options) error {
	return fmt.Errorf("native Browser has no destructive auto-uninstall action")
}

// Apply binds Init's real mcp-migrate action, without pretending that it also
// provisions Chromium, registers Pi, or supplies Headroom MCP's separate API.
func (b Browser) Apply(ctx context.Context, r initialization.Request) error {
	flags := []string{}
	if r.Options.DryRun {
		flags = append(flags, "--dry-run")
	}
	return b.invoke(ctx, "mcp-migrate", flags...)
}
