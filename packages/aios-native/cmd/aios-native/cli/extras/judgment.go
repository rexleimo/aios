package extras

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

const judgmentHelp = `Usage: aios judgment <status|enable|disable> [vendor] [options]

Manage the opt-in System One judgment gate (off until enabled).

Subcommands:
  status [vendor]   Inspect judgment configuration and credential availability
  enable [vendor]   Enable judgment for vendor (default: typesafe)
  disable [vendor]  Disable judgment for vendor (default: typesafe)

Options:
  --vendor <name>   Vendor name (default: typesafe)
  --config <path>   Explicit judgment config.json path
  --json            Emit JSON output
  -h, --help        Show this help message
`

func runJudgment(_ context.Context, args []string, cfg Config) error {
	if len(args) == 0 || isHelpRequest(args) {
		_, err := fmt.Fprint(cfg.Output, judgmentHelp)
		return err
	}
	sub := args[0]
	rest := args[1:]
	if isHelpRequest(rest) {
		_, err := fmt.Fprint(cfg.Output, judgmentHelp)
		return err
	}
	vendorDefault := "typesafe"
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		vendorDefault = rest[0]
		rest = rest[1:]
	}
	fs := flag.NewFlagSet("judgment "+sub, flag.ContinueOnError)
	fs.SetOutput(cfg.Error)
	vendor := fs.String("vendor", vendorDefault, "judgment vendor")
	configPath := fs.String("config", "", "explicit config path")
	asJSON := fs.Bool("json", false, "output JSON")
	help := fs.Bool("help", false, "show help")
	shortHelp := fs.Bool("h", false, "show help")
	fs.Usage = func() { _, _ = fmt.Fprint(cfg.Output, judgmentHelp) }

	if err := fs.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, writeErr := fmt.Fprint(cfg.Output, judgmentHelp)
			return writeErr
		}
		return err
	}
	if *help || *shortHelp {
		_, err := fmt.Fprint(cfg.Output, judgmentHelp)
		return err
	}
	opts := judgment.Options{
		ConfigPath: strings.TrimSpace(*configPath),
		CWD:        cfg.Workspace,
		Env:        envMapWithWorkspace(cfg.Workspace),
	}
	switch sub {
	case "status":
		avail, err := judgment.Availability(*vendor, judgment.Value{}, opts)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJudgmentJSON(cfg.Output, avail)
		}
		_, err = fmt.Fprintln(cfg.Output, judgment.DescribeAvailability(avail))
		return err
	case "enable", "disable":
		loaded := judgment.ReadConfig(opts)
		updated, err := judgment.ApplyOverride(loaded.Config, *vendor, c.O("enabled", sub == "enable"))
		if err != nil {
			return err
		}
		writtenPath, err := judgment.WriteConfig(updated, opts)
		if err != nil {
			return err
		}
		avail, err := judgment.Availability(*vendor, updated, opts)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJudgmentJSON(cfg.Output, c.O("ok", true, "action", sub, "vendor", *vendor, "configPath", writtenPath, "availability", avail))
		}
		_, err = fmt.Fprintln(cfg.Output, judgment.DescribeAvailability(avail))
		return err
	default:
		return fmt.Errorf("unknown judgment subcommand: %s (expected status, enable, or disable)", sub)
	}
}

func writeJudgmentJSON(output interface{ Write([]byte) (int, error) }, v judgment.Value) error {
	raw, err := p.Stringify(v, 2)
	if err != nil {
		return err
	}
	_, err = output.Write(append(raw, '\n'))
	return err
}
