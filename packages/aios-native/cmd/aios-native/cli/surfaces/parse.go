package surfaces

import (
	"fmt"
	"strings"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

type parsed struct {
	command, project                                               string
	options                                                        l.Options
	doctor                                                         d.Options
	json, help, check, selfUpdate, skipSelfUpdate                  bool
	initAgent                                                      string
	initAll, yesCompressionTools, yesHeadroomMCP, piCompatSelfHeal bool
}

func parse(command string, args []string) (parsed, error) {
	p := parsed{command: command}
	lifecycle := command == "setup" || command == "update" || command == "uninstall"
	for i := 0; i < len(args); i++ {
		token := args[i]
		name, value, equals := strings.Cut(token, "=")
		if token == "--" {
			if command == "setup" || command == "update" {
				if i+1 < len(args) {
					return p, fmt.Errorf("too many arguments for '%s'", command)
				}
			}
			break
		}
		if name == "--help" || name == "-h" {
			p.help = true
			continue
		}
		isValue := (command == "setup" || command == "update") && name == "--rex-projection-mode" || lifecycle && member(name, "--components", "--mode", "--client", "--scope", "--project-root", "--skills", "--install-mode", "--token-profile") || command == "doctor" && member(name, "--client", "--project-root", "--profile") || command == "init" && name == "--agent"
		if isValue {
			if !equals {
				i++
				if i >= len(args) || strings.HasPrefix(args[i], "--") {
					return p, fmt.Errorf("option '%s' argument missing", name)
				}
				value = args[i]
			}
			switch name {
			case "--components":
				p.options.Components = strings.Split(value, ",")
			case "--mode":
				p.options.WrapMode = value
			case "--client", "--agent":
				p.options.Client = value
				p.doctor.Client = value
				if name == "--agent" {
					p.initAgent = value
				}
			case "--scope":
				p.options.Scope = value
			case "--project-root":
				p.project = value
			case "--skills":
				p.options.Skills = strings.Split(value, ",")
			case "--install-mode":
				p.options.InstallMode = value
			case "--token-profile":
				p.options.TokenProfile = value
			case "--rex-projection-mode":
				p.options.RexProjectionMode = value
			case "--profile":
				p.doctor.Profile = value
			}
			continue
		}
		allowed := member(name, "--dry-run", "--json") || lifecycle && member(name, "--yes", "--retry", "--force", "--adopt-legacy-superpowers", "--apply-client-cost-settings", "--skip-playwright-install", "--with-playwright-install") || command == "update" && member(name, "--self-update", "--skip-self-update", "--check", "--skip-doctor") || command == "doctor" && member(name, "--strict", "--native", "--verbose", "--fix", "--global-security") || command == "init" && member(name, "--all", "--yes", "--adopt-legacy-superpowers", "--yes-compression-tools", "--yes-headroom-mcp", "--pi-compat-self-heal")
		if !allowed {
			if !strings.HasPrefix(name, "-") && (command == "uninstall" || command == "doctor") {
				continue
			}
			if !strings.HasPrefix(name, "-") && (command == "init" || command == "setup" || command == "update") {
				return p, fmt.Errorf("too many arguments for '%s': unexpected '%s'", command, token)
			}
			return p, fmt.Errorf("unknown option or argument '%s'", token)
		}
		if equals {
			return p, fmt.Errorf("option '%s' does not take a value", name)
		}
		switch name {
		case "--dry-run":
			p.options.DryRun = true
			p.doctor.DryRun = true
		case "--json":
			p.json = true
		case "--yes":
			p.options.Yes = true
		case "--retry":
			p.options.Retry = true
		case "--force":
			p.options.Force = true
		case "--skip-doctor":
			p.options.SkipDoctor = true
		case "--skip-playwright-install":
			p.options.SkipPlaywrightInstall = true
		case "--with-playwright-install":
			p.options.SkipPlaywrightInstall = false
		case "--adopt-legacy-superpowers":
			p.options.AdoptLegacySuperpowers = true
		case "--apply-client-cost-settings":
			p.options.ApplyClientCostSettings = true
		case "--all":
			p.options.Client = "all"
			p.initAll = true
		case "--yes-compression-tools":
			p.yesCompressionTools = true
		case "--yes-headroom-mcp":
			p.yesHeadroomMCP = true
		case "--pi-compat-self-heal":
			p.piCompatSelfHeal = true
		case "--strict":
			p.doctor.Strict = true
		case "--native":
			p.doctor.NativeOnly = true
		case "--verbose":
			p.doctor.Verbose = true
		case "--fix":
			p.doctor.Fix = true
		case "--global-security":
			p.doctor.GlobalSecurity = true
		case "--check":
			p.check = true
		case "--self-update":
			p.selfUpdate = true
		case "--skip-self-update":
			p.skipSelfUpdate = true
		}
	}
	return p, nil
}
func member(value string, allowed ...string) bool {
	for _, x := range allowed {
		if x == value {
			return true
		}
	}
	return false
}
