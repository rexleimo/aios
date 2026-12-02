package extras

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/hud"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

const hudHelp = `Usage: aios hud [session-id] [options]

Render live ContextDB session HUD state (checkpoints, dispatch, harness, quality gates).

Options:
  --preset <name>    HUD layout preset: minimal, focused, full (default: focused)
  --session <id>     ContextDB session ID (defaults to latest session)
  --provider <name>  Filter latest session by provider (codex, claude, gemini, opencode)
  --fast             Skip state/checkpoint/suggestion enrichment for faster reads
  --json             Emit raw HUD state as JSON
  -h, --help         Show this help message
`

type hudRegistry struct{ clients.Catalogue }

func (r hudRegistry) FromRuntime(ctx context.Context, runtime string) (string, bool, error) {
	return r.Runtime(ctx, runtime)
}

func (r hudRegistry) Provider(ctx context.Context, provider string) (views.ProviderInfo, error) {
	view, err := r.Catalogue.Provider(ctx, provider)
	return views.ProviderInfo{
		Agent:         view.Agent,
		TeamSupported: view.TeamSupported,
		Choices:       view.Choices,
	}, err
}

func runHUD(ctx context.Context, args []string, cfg Config) error {
	if isHelpRequest(args) {
		_, err := fmt.Fprint(cfg.Output, hudHelp)
		return err
	}

	fs := flag.NewFlagSet("hud", flag.ContinueOnError)
	fs.SetOutput(cfg.Error)
	preset := fs.String("preset", "focused", "minimal|focused|full")
	sessionID := fs.String("session", "", "ContextDB session ID")
	provider := fs.String("provider", "", "provider filter")
	fast := fs.Bool("fast", false, "fast read")
	asJSON := fs.Bool("json", false, "output JSON")
	help := fs.Bool("help", false, "show help")
	shortHelp := fs.Bool("h", false, "show help")
	fs.Usage = func() { _, _ = fmt.Fprint(cfg.Output, hudHelp) }

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, writeErr := fmt.Fprint(cfg.Output, hudHelp)
			return writeErr
		}
		return err
	}
	if *help || *shortHelp {
		_, err := fmt.Fprint(cfg.Output, hudHelp)
		return err
	}

	normalizedPreset := strings.ToLower(strings.TrimSpace(*preset))
	if normalizedPreset != "minimal" && normalizedPreset != "focused" && normalizedPreset != "full" {
		return fmt.Errorf("--preset must be one of: minimal, focused, full")
	}

	session := strings.TrimSpace(*sessionID)
	extra := fs.Args()
	if len(extra) > 1 || (len(extra) == 1 && session != "") {
		return fmt.Errorf("too many arguments for 'hud'")
	}
	if len(extra) == 1 {
		session = strings.TrimSpace(extra[0])
	}

	ctxOwner := &lifecycle.Context{
		Workspace: cfg.Workspace,
		Env:       envMapWithWorkspace(cfg.Workspace),
	}
	defer func() { _ = ctxOwner.Close() }()

	ops := &views.Operations{
		Context:  ctxOwner,
		Registry: hudRegistry{},
	}
	request := p.Obj(
		p.Field("sessionId", p.Str(session)),
		p.Field("provider", p.Str(strings.ToLower(strings.TrimSpace(*provider)))),
		p.Field("fast", p.Bool(*fast)),
	)
	state, err := ops.HUD(ctx, request)
	if err != nil {
		return err
	}
	if *asJSON {
		raw, err := json.MarshalIndent(state, "", "  ")
		if err != nil {
			return err
		}
		_, err = cfg.Output.Write(append(raw, '\n'))
		return err
	}
	rendered := hud.Render(state, p.Obj(p.Field("preset", p.Str(normalizedPreset))))
	_, err = fmt.Fprint(cfg.Output, rendered)
	return err
}
