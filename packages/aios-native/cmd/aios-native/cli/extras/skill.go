package extras

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	surfaceentry "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

const skillHelp = `Usage: aios skill <list|install|sync|remove|diagnose> [options] [skills...]

Manage AIOS canonical skills across supported coding clients.

Subcommands:
  list       List catalog skills matching client and scope
  install    Install managed skills to client directories
  sync       Sync canonical skill-sources into repo generated targets
  remove     Remove managed skills from client directories
  diagnose   Verify managed skill installations for drift or missing entries

Options:
  --client <name>        Target client (default: all)
  --scope <scope>        Skill scope: global or project (default: global)
  --install-mode <mode>  Install mode: copy or link (default: copy)
  --skills <csv>         Comma-separated skill names to filter
  --root <dir>           Catalog/install root directory
  --project-root <dir>   Project workspace directory
  --force                Force overwrite existing managed installs
  --dry-run              Preview without mutating files
  --json                 Emit JSON output (for list/sync)
  -h, --help             Show this help message
`

func runSkill(ctx context.Context, args []string, cfg Config) error {
	if len(args) == 0 || isHelpRequest(args) {
		_, err := fmt.Fprint(cfg.Output, skillHelp)
		return err
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if strings.HasPrefix(sub, "-") {
		return fmt.Errorf("unknown option: %s", args[0])
	}
	switch sub {
	case "list", "install", "sync", "remove", "uninstall", "diagnose", "doctor":
	default:
		return fmt.Errorf("unknown skill subcommand: %s", args[0])
	}

	fs := flag.NewFlagSet("skill "+sub, flag.ContinueOnError)
	fs.SetOutput(cfg.Error)
	client := fs.String("client", "all", "target client")
	scope := fs.String("scope", "global", "global|project")
	installMode := fs.String("install-mode", "copy", "copy|link")
	skillsCSV := fs.String("skills", "", "comma-separated skill names")
	rootDir := fs.String("root", "", "catalog/install root")
	projectRoot := fs.String("project-root", "", "project root")
	force := fs.Bool("force", false, "force overwrite")
	dryRun := fs.Bool("dry-run", false, "dry run")
	asJSON := fs.Bool("json", false, "output JSON")
	help := fs.Bool("help", false, "show help")
	shortHelp := fs.Bool("h", false, "show help")
	fs.Usage = func() { _, _ = fmt.Fprint(cfg.Output, skillHelp) }

	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, writeErr := fmt.Fprint(cfg.Output, skillHelp)
			return writeErr
		}
		return err
	}
	if *help || *shortHelp {
		_, err := fmt.Fprint(cfg.Output, skillHelp)
		return err
	}

	project := strings.TrimSpace(*projectRoot)
	if project == "" {
		project = cfg.Workspace
	}
	root := strings.TrimSpace(*rootDir)
	if root == "" {
		root = strings.TrimSpace(os.Getenv("AIOS_ROOT_DIR"))
	}
	if root == "" {
		root = project
	}

	selectedSkills := parseSkillSelection(*skillsCSV, fs.Args())
	opts := l.Options{
		Client:      strings.TrimSpace(*client),
		Scope:       strings.TrimSpace(*scope),
		InstallMode: strings.TrimSpace(*installMode),
		Skills:      selectedSkills,
		Force:       *force,
		DryRun:      *dryRun,
	}

	if sub == "sync" {
		if *dryRun {
			if *asJSON {
				_, err := fmt.Fprintln(cfg.Output, `{"dryRun":true,"synced":false}`)
				return err
			}
			_, err := fmt.Fprintf(cfg.Output, "[dry-run] skill sync root=%s\n", root)
			return err
		}
		syncSvc := surfaceentry.NewSkillSync(root, cfg.Output)
		res, err := syncSvc.Sync(ctx, root)
		if err != nil {
			return err
		}
		if *asJSON {
			raw, err := res.Encode("  ", false)
			if err != nil {
				return err
			}
			_, err = cfg.Output.Write(append(raw, '\n'))
			return err
		}
		_, err = fmt.Fprintf(cfg.Output, "[ok] synced skills for %s\n", root)
		return err
	}

	svc, err := newSkillService(root, project, cfg)
	if err != nil {
		return err
	}
	switch sub {
	case "list":
		entries, err := svc.List(ctx, opts)
		if err != nil {
			return err
		}
		if *asJSON {
			raw, err := json.MarshalIndent(entries, "", "  ")
			if err != nil {
				return err
			}
			_, err = cfg.Output.Write(append(raw, '\n'))
			return err
		}
		if len(entries) == 0 {
			_, err := fmt.Fprintln(cfg.Output, "No matching skills found.")
			return err
		}
		for _, item := range entries {
			if _, err := fmt.Fprintf(cfg.Output, "%s\t%s\n", item.Name, item.RelativePath); err != nil {
				return err
			}
		}
		return nil
	case "install":
		return svc.Install(ctx, opts)
	case "remove", "uninstall":
		return svc.Uninstall(ctx, opts)
	case "diagnose", "doctor":
		return svc.Doctor(ctx, opts)
	default:
		return fmt.Errorf("unknown skill subcommand: %s", sub)
	}
}

func newSkillService(root, project string, cfg Config) (skills.Service, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return skills.Service{}, err
	}
	env := envMapWithWorkspace(project)
	homes := surfaceentry.ClientHomes(surfaceentry.Invocation{HomeDir: home, Env: env})
	return skills.Service{
		Root:    root,
		Project: project,
		Home:    home,
		Homes:   homes,
		Output:  cfg.Output,
	}, nil
}

func parseSkillSelection(csv string, extra []string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(raw string) {
		name := strings.TrimSpace(raw)
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, part := range strings.Split(csv, ",") {
		add(part)
	}
	for _, arg := range extra {
		add(arg)
	}
	return out
}
