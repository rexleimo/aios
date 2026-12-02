package cli

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type MCPOptions struct {
	Subcommand     string   `json:"subcommand"`
	Name           string   `json:"name"`
	Client         string   `json:"client"`
	Scope          string   `json:"scope"`
	JSON           bool     `json:"json"`
	Format         string   `json:"format"`
	DryRun         bool     `json:"dryRun"`
	Adopt          bool     `json:"adopt"`
	Restore        bool     `json:"restore"`
	Force          bool     `json:"force"`
	BrowserRuntime bool     `json:"browserRuntime"`
	Entry          *v.Value `json:"entry"`
	HomeDir        string   `json:"homeDir"`
	ProjectRoot    string   `json:"projectRoot"`
	LedgerDir      string   `json:"ledgerDir"`
	File           string   `json:"file"`
	BackupDir      string   `json:"backupDir"`
}
type MCPParsed struct {
	Mode    string     `json:"mode"`
	Help    bool       `json:"help"`
	Command string     `json:"command"`
	Options MCPOptions `json:"options"`
}
type UsageError struct{ Message string }

func (e *UsageError) Error() string {
	if strings.Contains(e.Message, "mcp") {
		return "error: " + e.Message
	}
	return "error: " + e.Message + " [mcp]"
}
func (e *UsageError) ExitCode() int           { return 2 }
func usage(message string) (MCPParsed, error) { return MCPParsed{}, &UsageError{message} }
func ParseMCP(argv []string) (MCPParsed, error) {
	rest := []string{}
	if len(argv) > 0 {
		rest = argv[1:]
	}
	verb := ""
	if len(rest) > 0 {
		verb = strings.ToLower(strings.TrimSpace(rest[0]))
	}
	valid := false
	for _, candidate := range []string{"list", "add", "remove", "enable", "disable", "adopt", "doctor"} {
		valid = valid || verb == candidate
	}
	help := false
	for _, arg := range rest {
		help = help || arg == "-h" || arg == "--help"
	}
	readOnly := verb == "list" || verb == "doctor"
	options := MCPOptions{Subcommand: verb, Scope: "home"}
	if readOnly {
		options.Client = "all"
		options.Scope = "all"
	}
	parsed := MCPParsed{Mode: "command", Command: "mcp", Options: options}
	if help || !valid {
		if verb != "" && !strings.HasPrefix(verb, "-") && !valid {
			return usage(fmt.Sprintf("unknown mcp verb %q (use: list, add, remove, enable, disable, adopt, doctor)", verb))
		}
		if !help {
			for _, arg := range rest {
				if strings.HasPrefix(arg, "-") {
					return usage("unknown option for mcp: " + arg + " (mcp needs a verb: list, add, remove, enable, disable, adopt, doctor)")
				}
			}
		}
		parsed.Mode = "help"
		parsed.Help = true
		if !valid {
			parsed.Options.Subcommand = ""
		}
		return parsed, nil
	}
	flags := map[string]string{}
	booleans := map[string]bool{}
	arguments := []*v.Value{}
	environment := v.NewObject()
	positionals := []string{}
	shared := map[string]bool{"--json": true, "--format": true, "--client": true, "--scope": true, "--home-dir": true, "--project-root": true, "--ledger-dir": true, "--file": true}
	entryFlags := map[string]bool{"--backup-dir": true, "--command": true, "--arg": true, "--type": true, "--env": true, "--cwd": true, "--timeout": true, "--startup-timeout-sec": true, "--lifecycle": true, "--enabled": true, "--entry": true, "--browser-runtime": true, "--dry-run": true, "--adopt": true}
	booleanFlags := map[string]bool{"--json": true, "--enabled": true, "--browser-runtime": true, "--dry-run": true, "--adopt": true, "--restore": true, "--force": true}
	positionalOnly := false
	for i := 1; i < len(rest); i++ {
		arg := rest[i]
		if arg == "--" {
			positionalOnly = true
			continue
		}
		if positionalOnly || !strings.HasPrefix(arg, "-") {
			if trimmed := strings.TrimSpace(arg); trimmed != "" {
				positionals = append(positionals, trimmed)
			}
			continue
		}
		name, value, inline := strings.Cut(arg, "=")
		allowed := shared[name] || !readOnly && entryFlags[name] || verb == "add" && name == "--restore" || verb == "remove" && name == "--force"
		if !allowed {
			return usage("unknown option '" + name + "'")
		}
		if booleanFlags[name] {
			booleans[name] = true
			continue
		}
		if !inline {
			if i+1 >= len(rest) {
				return usage("option '" + name + "' argument missing")
			}
			i++
			value = rest[i]
		}
		switch name {
		case "--arg":
			arguments = append(arguments, v.NewString(value))
		case "--env":
			key, entry, found := strings.Cut(value, "=")
			if !found || key == "" {
				return usage(fmt.Sprintf("--env expects KEY=VALUE (got %q)", value))
			}
			environment.Set(key, v.NewString(entry))
		default:
			flags[name] = value
		}
	}
	if len(positionals) > 1 {
		return usage(fmt.Sprintf("mcp %s takes one server name (got %d)", verb, len(positionals)))
	}
	if len(positionals) > 0 {
		options.Name = positionals[0]
	}
	options.JSON = booleans["--json"]
	options.Format = flags["--format"]
	if flags["--client"] != "" {
		options.Client = strings.ToLower(strings.TrimSpace(flags["--client"]))
	}
	if flags["--scope"] != "" {
		options.Scope = strings.ToLower(strings.TrimSpace(flags["--scope"]))
	}
	options.DryRun = booleans["--dry-run"]
	options.Adopt = booleans["--adopt"]
	options.Restore = booleans["--restore"]
	options.Force = booleans["--force"]
	options.BrowserRuntime = booleans["--browser-runtime"]
	options.HomeDir = flags["--home-dir"]
	options.ProjectRoot = flags["--project-root"]
	options.LedgerDir = flags["--ledger-dir"]
	options.File = flags["--file"]
	options.BackupDir = flags["--backup-dir"]
	if options.Scope != "home" && options.Scope != "project" && options.Scope != "all" {
		return usage(fmt.Sprintf("--scope must be home, project, or all (got %q)", options.Scope))
	}
	if readOnly {
		if options.File != "" && (options.Client == "all" || options.Scope == "all") {
			return usage("--file needs a single landing: pass --client <id> and --scope home|project")
		}
	} else {
		if options.Scope == "all" {
			return usage("mcp " + verb + " needs --scope home or project, not all")
		}
		if options.Client == "" || options.Client == "all" {
			return usage("mcp " + verb + " needs --client <id>; \"all\" is only for list/doctor")
		}
		if options.Name == "" {
			return usage("mcp " + verb + " requires a server name")
		}
		raw, present := flags["--entry"]
		if present {
			entry, err := v.Parse([]byte(raw))
			if err != nil {
				return usage("--entry must be valid JSON (" + err.Error() + ")")
			}
			if entry == nil || entry.Kind != v.Object {
				return usage("--entry must be a JSON object of MCP server fields")
			}
			if verb == "add" || verb == "adopt" {
				options.Entry = entry
			}
		}
		if verb == "add" && !present {
			entry := v.NewObject()
			for _, pair := range [][2]string{{"--command", "command"}, {"--type", "type"}, {"--cwd", "cwd"}, {"--lifecycle", "lifecycle"}} {
				if flags[pair[0]] != "" {
					entry.Set(pair[1], v.NewString(flags[pair[0]]))
				}
			}
			if len(arguments) > 0 {
				entry.Set("args", v.NewArray(arguments...))
			}
			if len(environment.Members) > 0 {
				entry.Set("env", environment)
			}
			for _, pair := range [][2]string{{"--timeout", "timeout"}, {"--startup-timeout-sec", "startupTimeoutSec"}} {
				if raw, ok := flags[pair[0]]; ok {
					trimmed := strings.TrimSpace(raw)
					var number float64
					if trimmed != "" {
						var err error
						number, err = strconv.ParseFloat(trimmed, 64)
						if err != nil {
							number = math.NaN()
						}
					}
					if math.IsNaN(number) || math.IsInf(number, 0) || number < 0 {
						return usage("undefined must be a non-negative number of seconds")
					}
					entry.Set(pair[1], v.NewNumber(number))
				}
			}
			if booleans["--enabled"] {
				entry.Set("enabled", v.NewBool(true))
			}
			if len(entry.Members) == 0 {
				return usage("mcp add needs --entry <json> or at least --command")
			}
			options.Entry = entry
		}
		if verb != "add" && verb != "adopt" && (present || booleans["--enabled"]) {
			return usage("mcp " + verb + " does not take entry flags")
		}
	}
	if options.Format == "json" {
		options.JSON = true
	}
	parsed.Options = options
	return parsed, nil
}
