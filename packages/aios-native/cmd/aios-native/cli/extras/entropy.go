package extras

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/lifecycle/govern/entropy"
)

const entropyHelp = `Usage: aios entropy-gc [auto|dry-run|off] [options]

Auto-archive stale ContextDB dispatch artifacts with rollback manifests.

Options:
  --session <id>         ContextDB session ID (required unless mode=off)
  --mode <mode>          Execution mode: auto, dry-run, off (default: auto)
  --retain <n>           Number of newest artifacts to keep (default: 5)
  --min-age-hours <n>    Minimum artifact age in hours before archival (default: 24)
  --contextdb-root <dir> ContextDB root directory (default: <workspace>/memory/context-db)
  --json                 Emit JSON report
  -h, --help             Show this help message
`

func runEntropyGC(ctx context.Context, args []string, cfg Config) error {
	if len(args) == 0 || isHelpRequest(args) {
		_, err := fmt.Fprint(cfg.Output, entropyHelp)
		return err
	}
	modeDefault := "auto"
	flagArgs := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		modeDefault = args[0]
		flagArgs = args[1:]
	}
	fs := flag.NewFlagSet("entropy-gc", flag.ContinueOnError)
	fs.SetOutput(cfg.Error)
	sessionID := fs.String("session", "", "ContextDB session ID")
	mode := fs.String("mode", modeDefault, "auto|dry-run|off")
	retain := fs.Int("retain", 5, "newest artifacts to retain")
	minAgeHours := fs.Int("min-age-hours", 24, "minimum artifact age in hours")
	cdbRoot := fs.String("contextdb-root", "", "canonical ContextDB root")
	asJSON := fs.Bool("json", false, "output JSON")
	help := fs.Bool("help", false, "show help")
	shortHelp := fs.Bool("h", false, "show help")
	fs.Usage = func() { _, _ = fmt.Fprint(cfg.Output, entropyHelp) }

	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, writeErr := fmt.Fprint(cfg.Output, entropyHelp)
			return writeErr
		}
		return err
	}
	if *help || *shortHelp {
		_, err := fmt.Fprint(cfg.Output, entropyHelp)
		return err
	}
	contextRoot := strings.TrimSpace(*cdbRoot)
	if contextRoot == "" {
		contextRoot = filepath.Join(cfg.Workspace, "memory", "context-db")
	}
	report, err := entropy.Execute(ctx, entropy.Config{
		Workspace:     cfg.Workspace,
		ContextDBRoot: contextRoot,
	}, entropy.Options{
		SessionID:   *sessionID,
		Mode:        *mode,
		Retain:      *retain,
		MinAgeHours: *minAgeHours,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		_, err = cfg.Output.Write(append(raw, '\n'))
		return err
	}
	_, err = fmt.Fprintln(cfg.Output, entropy.Summary(report))
	return err
}
