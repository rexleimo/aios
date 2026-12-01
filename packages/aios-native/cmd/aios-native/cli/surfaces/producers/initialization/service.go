package initialization

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/compression"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/hooks"
	skill "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

type Service struct {
	config Config
	close  func() error
}

func New(c Config) (*Service, error) {
	var err error
	if c.Workspace == "" {
		c.Workspace, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	c.Workspace, err = files.ResolvePath(c.Workspace)
	if err != nil {
		return nil, err
	}
	if c.Environment == nil {
		c.Environment = map[string]string{}
		for _, pair := range os.Environ() {
			if key, value, ok := strings.Cut(pair, "="); ok {
				c.Environment[key] = value
			}
		}
	}
	if c.Home == "" {
		c.Home, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}
	if c.Homes == nil {
		c.Homes = entry.ClientHomes(entry.Invocation{HomeDir: c.Home, Env: c.Environment})
	}
	if c.Output == nil {
		c.Output = io.Discard
	}
	if c.Warning == nil {
		c.Warning = c.Output
	}
	if c.Detector == nil {
		env := []string{}
		for key, value := range c.Environment {
			env = append(env, key+"="+value)
		}
		c.Detector = ExecutableDetector{Environment: env, Cwd: c.Workspace}
	}
	s := &Service{config: c}
	if c.Compression == nil {
		tools, e := compression.New(compression.Config{Home: c.Home, Workspace: c.Workspace, Environment: c.Environment, Consent: c.ToolConsent, HeadroomMCP: c.HeadroomMCP, Output: c.Output})
		if e != nil {
			return nil, e
		}
		s.config.Compression = compressionStep{tools: tools}
	}
	if c.Memory == nil {
		memory, err := NewCanonicalMemory(c.Workspace, c.Environment, c.Clock)
		if err != nil {
			return nil, err
		}
		s.config.Memory = memory
		s.close = memory.Close
	}
	if c.Skills == nil {
		s.config.Skills = skill.Service{Root: c.InstallRoot, Project: c.Workspace, Home: c.Home, Homes: c.Homes, Output: c.Output}
	}
	return s, nil
}
func (s *Service) Close() error {
	if s.close != nil {
		return s.close()
	}
	return nil
}
func (s *Service) Initialize(ctx context.Context, o l.Options) error {
	_, err := s.Run(ctx, o)
	return err
}
func (s *Service) request(o l.Options) Request {
	agent := s.config.Agent
	if agent == "" && o.Client != "" && o.Client != "all" {
		agent = o.Client
	}
	return Request{Options: o, Agent: agent, All: s.config.All, YesCompressionTools: o.Yes || s.config.YesCompressionTools, YesHeadroomMCP: o.Yes || s.config.YesHeadroomMCP, PiCompatSelfHeal: s.config.PiCompatSelfHeal, InstallRoot: s.config.InstallRoot, Workspace: s.config.Workspace}
}
func (s *Service) log(format string, args ...any) { fmt.Fprintf(s.config.Output, format+"\n", args...) }
func (s *Service) warning(report *Report, step string, err error) {
	report.Warnings = append(report.Warnings, Warning{Step: step, Detail: err.Error()})
	fmt.Fprintf(s.config.Warning, "[warn] %s: %s\n", step, err)
	var missing *MissingOwner
	if errors.As(err, &missing) {
		s.missing(report, missing.Operation)
	}
}
func (s *Service) missing(report *Report, operation string) {
	for _, name := range report.Missing {
		if name == operation {
			return
		}
	}
	report.Missing = append(report.Missing, operation)
}
func (s *Service) step(ctx context.Context, report *Report, name string, owner Step, request Request) {
	if owner == nil {
		s.warning(report, name, &MissingOwner{Operation: name})
		return
	}
	if err := owner.Apply(ctx, request); err != nil {
		s.warning(report, name, err)
	}
}
func (s *Service) Run(ctx context.Context, o l.Options) (report Report, err error) {
	report.Agents = []string{}
	report.Markers = []MarkerResult{}
	report.Hooks = []hooks.Result{}
	report.Warnings = []Warning{}
	report.Missing = []string{}
	if err = ctx.Err(); err != nil {
		return report, err
	}
	r := s.request(o)
	if err = validateAgent(r.Agent); err != nil {
		return report, err
	}
	// Preview cannot enter any runtime, registry, marker, hook, index or tool port.
	// The public lifecycle preview owns the exact CLI-facing preview grammar.
	if o.DryRun {
		s.log("[preview] init: markers, hooks, skills-index, personas, workspace, rex-projection")
		return report, nil
	}
	if s.config.Workflow == nil {
		return report, &MissingOwner{Operation: "workflow preparation/reconciliation"}
	}
	if err = s.config.Workflow.Prepare(ctx, o.AdoptLegacySuperpowers); err != nil {
		return report, err
	}
	r.Agents = s.selectAgents(ctx, r)
	report.Agents = append(report.Agents, r.Agents...)
	if err = ctx.Err(); err != nil {
		return report, err
	}
	if len(r.Agents) == 0 {
		s.log("No supported AI coding agents detected.")
		s.log("Supported: claude, codex, gemini, opencode, hermes, grok, workbuddy, pi, zcode, qoder")
		s.log("Use --all to initialize for all agents regardless of detection.")
		report.Complete = true
		return report, nil
	}
	s.log("AIOS Init")
	s.log("Workspace: %s", r.Workspace)
	s.log("Agents detected: %s", strings.Join(r.Agents, ", "))
	if report.WorkspaceCreated, err = s.config.Memory.InitializeWorkspace(ctx); err != nil {
		return report, err
	}
	if report.SkillsIndexed, err = s.config.Memory.RebuildSkillIndex(ctx); err != nil {
		return report, err
	}
	for _, layer := range []string{"persona", "user"} {
		var layerErr error
		if s.config.Identity == nil {
			layerErr = &MissingOwner{Operation: "identity:" + layer}
		} else {
			layerErr = s.config.Identity.Ensure(ctx, layer)
		}
		if layerErr != nil {
			label := "persona init skipped"
			if layer == "user" {
				label = "user profile init skipped"
			}
			s.warning(&report, label, layerErr)
		}
	}
	if e := s.config.Memory.EnsureWorkspaceMemory(ctx); e != nil {
		s.warning(&report, "workspace memory init skipped", e)
	}
	// Unlike optional migrations below, the original tool phase is not caught.
	if s.config.Compression == nil {
		return report, &MissingOwner{Operation: "compression tools"}
	}
	if err = s.config.Compression.Apply(ctx, r); err != nil {
		return report, err
	}
	seen := map[string]bool{}
	for _, id := range r.Agents {
		if err = ctx.Err(); err != nil {
			return report, err
		}
		a, _ := agent(id)
		if seen[a.Config] {
			s.log("%s: shares %s (already processed)", id, a.Config)
			continue
		}
		seen[a.Config] = true
		marker, e := EnsureMarker(ctx, r.Workspace, a.Config, false)
		if e != nil {
			return report, e
		}
		report.Markers = append(report.Markers, marker)
		s.log("%s: %s", a.Config, marker.Reason)
		if a.Hook != "" {
			result, e := s.config.Hooks.Apply(ctx, r.Workspace, id, false)
			if e != nil {
				var missing *hooks.MissingRuntime
				if errors.As(e, &missing) {
					s.missing(&report, "native hook execution bindings")
				}
				return report, e
			}
			report.Hooks = append(report.Hooks, result)
			s.log("%s: %s", a.Hook, result.Reason)
		} else {
			s.log("- %s: no hook support (bridge provides save guard)", id)
		}
	}
	s.step(ctx, &report, "MCP config migration", s.config.Migration, r)
	skillOptions := o
	skillOptions.Client = "all"
	skillOptions.Scope = "global"
	skillOptions.InstallMode = "copy"
	skillOptions.Skills = []string{}
	if e := s.config.Skills.Install(ctx, skillOptions); e != nil {
		s.warning(&report, "global skill install", e)
	}
	for _, id := range r.Agents {
		switch id {
		case "pi":
			s.step(ctx, &report, "Pi extension/MCP/compat", s.config.Pi, r)
		case "zcode":
			s.step(ctx, &report, "ZCode agents plugin setup", s.config.Zcode, r)
		}
	}
	s.step(ctx, &report, "Rex workflow skill projection", s.config.Rex, r)
	if err = ctx.Err(); err != nil {
		return report, err
	}
	if len(report.Missing) > 0 {
		return report, &Incomplete{Missing: append([]string{}, report.Missing...)}
	}
	report.Complete = true
	s.log("Done. Run your agent directly to start using the context registry.")
	return report, nil
}

var _ l.InitPort = (*Service)(nil)

type compressionStep struct{ tools *compression.Service }

func (s compressionStep) Apply(ctx context.Context, r Request) error {
	_, err := s.tools.Ensure(ctx, compression.Options{DryRun: r.Options.DryRun, YesCompressionTools: r.YesCompressionTools, YesHeadroomMCP: r.YesHeadroomMCP, Agents: r.Agents})
	return err
}
