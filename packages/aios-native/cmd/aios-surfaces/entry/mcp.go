package entry

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/mcp"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/wire/cli"
)

type Invocation struct {
	RootDir, ProjectRoot, HomeDir, TempDir string
	Env                                    map[string]string
	ClientHomeOverrides                    map[string]string
}

func DefaultInvocation() (Invocation, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Invocation{}, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return Invocation{}, err
	}
	env := map[string]string{}
	for _, row := range os.Environ() {
		key, value, ok := strings.Cut(row, "=")
		if ok {
			env[key] = value
		}
	}
	return Invocation{RootDir: cwd, ProjectRoot: cwd, HomeDir: home, TempDir: os.TempDir(), Env: env}, nil
}
func ClientHomes(inv Invocation) map[string]string {
	xdg := inv.Env["XDG_CONFIG_HOME"]
	if !filepath.IsAbs(xdg) {
		xdg = filepath.Join(inv.HomeDir, ".config")
	}
	result := map[string]string{}
	for _, client := range []string{"codex", "claude", "gemini", "opencode", "hermes", "grok", "workbuddy", "pi", "zcode", "qoder"} {
		fallback := filepath.Join(inv.HomeDir, "."+client)
		if client == "opencode" {
			fallback = filepath.Join(xdg, client)
		}
		key := strings.ToUpper(client) + "_HOME"
		if client == "pi" {
			key = "PI_CODING_AGENT_DIR"
			fallback = filepath.Join(inv.HomeDir, ".pi", "agent")
		}
		raw := inv.Env[key]
		if raw == "~" {
			raw = inv.HomeDir
		} else if strings.HasPrefix(raw, "~/") {
			raw = filepath.Join(inv.HomeDir, raw[2:])
		}
		if filepath.IsAbs(raw) {
			fallback = raw
		}
		if client == "qoder" && !filepath.IsAbs(raw) {
			candidate := filepath.Join(inv.HomeDir, ".qoder-cn")
			for _, marker := range []string{".qoder-app-status.json", "entry/qodercn.cmd", "plugins/installed_plugins_v2.json"} {
				if _, err := os.Stat(filepath.Join(candidate, marker)); err == nil {
					fallback = candidate
					break
				}
			}
		}
		if override, ok := inv.ClientHomeOverrides[client]; ok {
			fallback = override
		}
		result[client] = fallback
	}
	return result
}

func mcpHomes(inv Invocation) map[string]string {
	homes := ClientHomes(inv)
	homes["antigravity"] = inv.HomeDir
	return homes
}

type statusError struct{ code int }

func (e statusError) Error() string { return "" }
func (e statusError) ExitCode() int { return e.code }
func RunMCP(ctx context.Context, args []string, inv Invocation, out io.Writer) error {
	parsed, err := cli.ParseMCP(append([]string{"mcp"}, args...))
	if err != nil {
		return err
	}
	if parsed.Help {
		_, err = fmt.Fprintln(out, "Usage: aios mcp <list|add|remove|enable|disable|adopt|doctor>")
		return err
	}
	options := parsed.Options
	if options.HomeDir != "" {
		inv.HomeDir = options.HomeDir
	}
	if options.ProjectRoot != "" {
		inv.ProjectRoot = options.ProjectRoot
	}
	if options.LedgerDir == "" {
		stateHome := inv.Env["AIOS_HOME"]
		if !filepath.IsAbs(stateHome) {
			stateHome = filepath.Join(inv.HomeDir, ".aios")
		}
		options.LedgerDir = filepath.Join(stateHome, "mcp", "ledger")
	}
	owner, err := NewConfiguration()
	if err != nil {
		return err
	}
	files := filesystem.TransactionStore{TempRoot: inv.TempDir}
	engine := mcp.Engine{Documents: owner, Files: files}
	var result *v.Value
	if options.Subcommand == "list" || options.Subcommand == "doctor" {
		result, err = listMCP(ctx, owner, files, options, inv)
		if err != nil {
			return err
		}
	} else {
		landing, err := owner.Catalog.Resolve(options.Client, options.Scope, nil)
		if err != nil {
			return err
		}
		file := options.File
		if file == "" {
			home := mcpHomes(inv)[options.Client]
			if options.Scope == "project" {
				home = inv.ProjectRoot
			}
			file = filepath.Join(home, landing.File)
		}
		request := mcp.Request{Action: options.Subcommand, Client: options.Client, Scope: options.Scope, Name: options.Name, File: file, LedgerDir: options.LedgerDir, BackupDir: options.BackupDir, ExpectedRevision: inv.Env["AIOS_MCP_EXPECTED_REVISION"], Entry: options.Entry, DryRun: options.DryRun, Adopt: options.Adopt || options.Subcommand == "adopt", Restore: options.Restore, Force: options.Force, BrowserRuntime: options.BrowserRuntime}
		if options.Subcommand == "enable" || options.Subcommand == "disable" {
			supported := false
			for _, key := range landing.AllowedFields {
				supported = supported || key == "enabled"
			}
			if !supported {
				result = v.NewObject(v.Field("status", v.NewString("rejected")), v.Field("reason", v.NewString("field-not-supported-by-landing")), v.Field("field", v.NewString("enabled")))
				result.Set("hint", v.NewString(options.Client+"/"+options.Scope+" 的条目 schema 里没有 enabled 字段；开关要在该客户端自己的界面做，不在此伪造"))
			} else {
				entries, _, _, err := owner.ReadServers(ctx, landing, file)
				if err != nil {
					return err
				}
				actual := entries.Get(options.Name)
				if actual == nil {
					result = v.NewObject(v.Field("status", v.NewString("not-found")), v.Field("reason", v.NewString("entry-not-found")))
				} else if actual.Get("enabled").Truthy() == (options.Subcommand == "enable") {
					result = v.NewObject(v.Field("status", v.NewString("unchanged")))
				} else {
					request.Action = "add"
					request.Restore = true
					request.Entry = actual.Clone()
					request.Entry.Set("enabled", v.NewBool(options.Subcommand == "enable"))
				}
			}
		}
		if result == nil {
			result = engine.Apply(ctx, request)
		}
		response := v.NewObject(v.Field("schema", v.NewString("mcp.action.v1")), v.Field("command", v.NewString(options.Subcommand)), v.Field("serverName", v.NewString(options.Name)), v.Field("landing", v.NewObject(v.Field("clientId", v.NewString(options.Client)), v.Field("scope", v.NewString(options.Scope)), v.Field("file", v.NewString(file)), v.Field("format", v.NewString(landing.Format)), v.Field("entryPath", v.NewString(landing.EntryPath)))))
		for _, member := range result.Members {
			response.Set(member.Key, member.Value)
		}
		exit := 1
		for _, success := range []string{"installed", "restored", "uninstalled", "adopted", "unchanged", "planned", "verified", "ok"} {
			if response.Get("status").CoerceString() == success {
				exit = 0
			}
		}
		response.Set("exitCode", v.NewNumber(float64(exit)))
		result = response
	}
	raw, err := result.Encode("  ", false)
	if err != nil {
		return err
	}
	if options.JSON || options.Format == "json" {
		_, err = out.Write(append(raw, '\n'))
	} else {
		_, err = fmt.Fprintln(out, renderMCP(result))
	}
	if err != nil {
		return err
	}
	if result.Get("exitCode").Numeric != 0 {
		return statusError{int(result.Get("exitCode").Numeric)}
	}
	return nil
}
func listMCP(ctx context.Context, owner *c.Service, files filesystem.TransactionStore, options cli.MCPOptions, inv Invocation) (*v.Value, error) {
	homes := mcpHomes(inv)
	landings := v.NewArray()
	counts := v.NewObject()
	for _, key := range []string{"landings", "errors", "owned", "external", "keptDiffers", "adopted", "conflict", "servers"} {
		counts.Set(key, v.NewNumber(0))
	}
	seenClient, seenScope := false, false
	ledgers := v.NewArray()
	corrupt := false
	for _, landing := range owner.Landings(nil) {
		if options.Client != "all" && options.Client != landing.ClientID {
			continue
		}
		seenClient = true
		if options.Scope != "all" && options.Scope != landing.Scope {
			continue
		}
		seenScope = true
		directory := homes[landing.ClientID]
		if landing.Scope == "project" {
			directory = inv.ProjectRoot
		}
		file := filepath.Join(directory, landing.File)
		if options.File != "" {
			file = options.File
		}
		entries, _, status, readError := owner.ReadServers(ctx, landing, file)
		servers := v.NewArray()
		snapshot, err := files.Snapshot(ctx, filepath.Join(options.LedgerDir, landing.ClientID+".json"))
		if err != nil {
			return nil, err
		}
		ledger := mcp.DecodeLedger(landing.ClientID, snapshot)
		corrupt = corrupt || ledger.Corrupt != ""
		projected := v.NewObject(v.Field("clientId", v.NewString(landing.ClientID)), v.Field("scope", v.NewString(landing.Scope)), v.Field("file", v.NewString(file)), v.Field("format", v.NewString(landing.Format)), v.Field("status", v.NewString(status)), v.Field("servers", servers))
		if readError != nil {
			projected.Set("reason", v.NewString(readError.Error()))
			if status == "error" {
				counts.Get("errors").Numeric++
			}
		} else {
			projected.Set("entryPath", v.NewString(landing.EntryPath))
			projected.Set("writable", v.NewBool(landing.Writable))
			projected.Set("registered", v.NewBool(landing.Registered))
			projected.Set("unverifiedFields", stringArray(landing.UnverifiedFields))
			projected.Set("note", v.NewString(landing.Note))
			projected.Set("ledgerCorrupt", v.NewString(ledger.Corrupt))
			keys := entries.Keys()
			sort.Strings(keys)
			for _, name := range keys {
				entry := entries.Get(name)
				record := ledger.Entries.Get(landing.Scope + "/" + name)
				verdict := mcp.Classify(entry, nil, record)
				fields := entry.Keys()
				sort.Strings(fields)
				envKeys := entry.Get("env").Keys()
				sort.Strings(envKeys)
				origin, reason := "", ""
				verified := &v.Value{Kind: v.Null}
				if record != nil {
					if record.Get("origin") != nil {
						origin = record.Get("origin").CoerceString()
					}
					if record.Get("lastVerifiedAt") != nil {
						verified = record.Get("lastVerifiedAt")
					}
				}
				if verdict.Get("reason") != nil {
					reason = verdict.Get("reason").CoerceString()
				}
				ownership := verdict.Get("status").CoerceString()
				bucket := false
				if record != nil {
					bucket = record.Get("bucketCreated").Truthy()
				}
				servers.Items = append(servers.Items, v.NewObject(v.Field("name", v.NewString(name)), v.Field("fields", stringArray(fields)), v.Field("envKeys", stringArray(envKeys)), v.Field("fingerprint", v.NewString(mcp.Fingerprint(entry))), v.Field("ownership", v.NewString(ownership)), v.Field("origin", v.NewString(origin)), v.Field("reason", v.NewString(reason)), v.Field("bucketCreated", v.NewBool(bucket)), v.Field("lastVerifiedAt", verified)))
				counts.Get("servers").Numeric++
				key := ownership
				if ownership == "kept-differs" {
					key = "keptDiffers"
				}
				if count := counts.Get(key); count != nil {
					count.Numeric++
				}
			}
		}
		landings.Items = append(landings.Items, projected)
		if options.Subcommand == "doctor" {
			already := false
			for _, row := range ledgers.Items {
				already = already || row.Get("clientId").Text == landing.ClientID
			}
			if !already {
				ledgers.Items = append(ledgers.Items, v.NewObject(v.Field("clientId", v.NewString(landing.ClientID)), v.Field("path", v.NewString(snapshot.Path)), v.Field("missing", v.NewBool(ledger.Missing)), v.Field("corrupt", v.NewString(ledger.Corrupt))))
			}
		}
	}
	if !seenClient {
		return nil, fmt.Errorf("unknown MCP client: %s", options.Client)
	}
	if !seenScope {
		return nil, fmt.Errorf("unknown MCP landing: %s/%s", options.Client, options.Scope)
	}
	counts.Get("landings").Numeric = float64(len(landings.Items))
	schema := "mcp.list.v1"
	exit := 0
	drift := owner.LandingDrift()
	result := v.NewObject(v.Field("schema", v.NewString(schema)), v.Field("command", v.NewString(options.Subcommand)), v.Field("landings", landings), v.Field("counts", counts), v.Field("drift", drift))
	if options.Subcommand == "doctor" {
		result.Set("schema", v.NewString("mcp.action.v1"))
		result.Set("ledger", ledgers)
		asked := v.NewArray()
		for _, row := range drift.Items {
			if options.Client == "all" || row.Get("clientId").Text == options.Client {
				asked.Items = append(asked.Items, row)
			}
		}
		result.Set("driftInScope", asked)
		if corrupt || counts.Get("errors").Numeric > 0 || len(asked.Items) > 0 {
			exit = 1
		}
	}
	result.Set("exitCode", v.NewNumber(float64(exit)))
	return result, nil
}
func stringArray(strings []string) *v.Value {
	result := v.NewArray()
	for _, value := range strings {
		result.Items = append(result.Items, v.NewString(value))
	}
	return result
}
func renderMCP(result *v.Value) string {
	if result.Get("status") != nil {
		return result.Get("command").CoerceString() + ": " + result.Get("status").CoerceString()
	}
	var out strings.Builder
	for _, landing := range result.Get("landings").Items {
		fmt.Fprintf(&out, "%s/%s %s [%s]\n  file: %s  bucket: %s\n", landing.Get("clientId").Text, landing.Get("scope").Text, landing.Get("format").Text, landing.Get("status").Text, landing.Get("file").Text, landing.Get("entryPath").CoerceString())
		for _, server := range landing.Get("servers").Items {
			fmt.Fprintf(&out, "  - %s (%s)\n", server.Get("name").Text, server.Get("ownership").Text)
		}
	}
	return strings.TrimSuffix(out.String(), "\n")
}
