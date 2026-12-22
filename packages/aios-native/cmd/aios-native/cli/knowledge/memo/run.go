// Package memo implements the authored-core Memo CLI without a Node runtime.
package memo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd/hygiene"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

type Config struct {
	WorkspaceRoot   string
	Output          io.Writer
	Input           io.Reader
	Error           io.Writer
	RuntimeIdentity map[string]any
}

// Error retains Memo's stable domain code and frontend exit contract.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }
func (e *Error) ExitCode() int { return 1 }
func usage(message string) error {
	return &Error{"AIOS_MEMO_USAGE", message + "\n\nRun: aios memo --help"}
}

type command struct {
	ctx                 context.Context
	config              Config
	s                   *store.Store
	space               string
	queryOnly           bool
	entryMax, pinnedMax int
}

// Run accepts raw tokens following the memo family. Environment selects only
// paths, namespaces and limits; runtime authority comes exclusively from Config.
func Run(ctx context.Context, args []string, config Config) (err error) {
	var s *store.Store
	defer func() {
		if err == nil {
			return
		}
		var subErr *subcmd.Error
		if errors.As(err, &subErr) {
			err = &Error{Code: subErr.Code, Message: subErr.Message}
			return
		}
		var refusal *safety.Refusal
		if errors.As(err, &refusal) {
			err = &Error{Code: refusal.Code, Message: refusal.Detail}
			return
		}
		if _, ok := err.(interface{ ExitCode() int }); ok {
			return
		}
		code := ""
		if e, ok := err.(*store.Error); ok {
			code = e.Code
		}
		err = &Error{code, diagnosticMessage(err, s)}
	}()
	if config.Output == nil {
		config.Output = os.Stdout
	}
	if config.Error == nil {
		config.Error = os.Stderr
	}
	argv, workspace, help := parseArgs(args)
	if help {
		_, err = io.WriteString(config.Output, helpText(argv))
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if workspace != "" {
		config.WorkspaceRoot = workspace
	}
	if len(argv) > 0 && argv[0] == "sanitize" {
		return runSanitize(config, argv[1:])
	}
	s, err = store.Open(store.Config{Workspace: config.WorkspaceRoot})
	if err != nil {
		return err
	}
	space, err := activeSpace(s)
	if err != nil {
		return err
	}
	c := &command{
		ctx:       ctx,
		config:    config,
		s:         s,
		space:     space,
		queryOnly: len(argv) > 0 && (argv[0] == "search" || argv[0] == "recall"),
		entryMax:  bounded(os.Getenv("WORKSPACE_MEMORY_MEMO_ENTRY_MAX_CHARS"), 1400, 256, 12000),
		pinnedMax: bounded(os.Getenv("WORKSPACE_MEMORY_PINNED_MAX_CHARS"), 5000, 512, 20000),
	}
	if len(argv) == 0 {
		_, err = fmt.Fprintln(config.Output, helpText(nil))
		return err
	}
	switch argv[0] {
	case "use":
		space := store.NormalizeSpace(strings.Join(argv[1:], " "))
		if err := writeJSON(filepath.Join(s.StateRoot, "context-db", ".workspace-memory.json"), map[string]any{"activeSpace": space}); err != nil {
			return err
		}
		c.log("Active space: " + space)
		c.log("Workspace: " + s.WorkspaceRoot)
		return nil
	case "add":
		return c.add(argv)
	case "list":
		return c.list(argv)
	case "space":
		return c.spaces(argv)
	case "pin":
		return c.pin(argv)
	case "checkpoint":
		return c.checkpoint(argv)
	case "storage":
		return c.storageCommand(argv)
	case "recall":
		return subcmd.Recall(c.subContext(), argv)
	case "search":
		return c.search(argv)
	case "compact":
		return c.compact(argv)
	case "restore":
		return c.restore(argv)
	case "useful":
		return subcmd.Useful(c.subContext(), argv)
	case "supersede":
		return subcmd.Supersede(c.subContext(), argv)
	case "candidate":
		return subcmd.Candidate(c.subContext(), argv)
	case "hygiene":
		return hygiene.Run(c.subContext(), argv)
	case "report":
		return subcmd.Report(c.subContext(), argv)
	case "persona", "user":
		return subcmd.Persona(c.subContext(), argv)
	case "gui":
		return subcmd.GUI(c.subContext(), argv)
	default:
		return usage("Unknown memo subcommand: " + argv[0])
	}
}

func (c *command) subContext() *subcmd.Context {
	return &subcmd.Context{
		Ctx:             c.ctx,
		Store:           c.s,
		Space:           c.space,
		Output:          c.config.Output,
		Error:           c.config.Error,
		RuntimeIdentity: c.config.RuntimeIdentity,
		Storage:         c.storage,
		LegacyRows:      c.legacyRowsMatching,
	}
}

func (c *command) search(argv []string) error {
	positionals, f, err := c.splitFlags(argv)
	if err != nil {
		return err
	}
	if len(positionals) == 0 || positionals[0] != "search" {
		return usage("Usage: memo search <query> [--limit N] [--semantic] [--level summary|full]")
	}
	return subcmd.Search(c.subContext(), subcmd.SearchOptions{
		Query:          trim(strings.Join(positionals[1:], " ")),
		Limit:          f.limit,
		LegacyLimit:    f.legacyLimit,
		Scope:          f.scope,
		Agent:          f.agent,
		AsOf:           f.asOf,
		Level:          f.level,
		Semantic:       f.semantic,
		IncludeInvalid: f.includeInvalid,
		JSON:           f.json,
	})
}

func diagnosticMessage(err error, s *store.Store) string {
	var pathError *os.PathError
	if errors.As(err, &pathError) && errors.Is(pathError.Err, syscall.ENOTDIR) {
		return fmt.Sprintf("ENOTDIR: not a directory, %s '%s'", pathError.Op, pathError.Path)
	}
	message := err.Error()
	var failure *store.Error
	if errors.As(err, &failure) {
		if failure.Code == "extraction:bad-confidence" {
			prefix, quoted, ok := strings.Cut(message, " (got ")
			if ok && strings.HasSuffix(quoted, ")") {
				if text, e := strconv.Unquote(strings.TrimSuffix(quoted, ")")); e == nil {
					if jsonText, e := json.Marshal(text); e == nil {
						return prefix + " (got " + string(jsonText) + ")"
					}
				}
			}
		}
		if failure.Code == "AIOS_MEMO_STORAGE_JSONL_PARSE" || failure.Code == "AIOS_MEMO_STORAGE_JSON_PARSE" {
			raw, e := readText(failure.Path)
			if e != nil {
				return message
			}
			if failure.Code == "AIOS_MEMO_STORAGE_JSONL_PARSE" {
				lines := strings.Split(raw, "\n")
				if failure.Line < 1 || failure.Line > len(lines) {
					return message
				}
				raw = strings.TrimSuffix(lines[failure.Line-1], "\r")
			}
			return jsonDiagnostic(message, raw)
		}
	}
	if s != nil {
		file := filepath.Join(s.MemoRoot, "config.json")
		var syntax *json.SyntaxError
		if strings.HasPrefix(message, "Invalid memo storage config at "+file+": ") && errors.As(err, &syntax) {
			if raw, e := readText(file); e == nil {
				return jsonDiagnostic(message, raw)
			}
		}
	}
	return message
}

func jsonDiagnostic(message, raw string) string {
	var parsed any
	parseError := json.Unmarshal([]byte(raw), &parsed)
	if parseError == nil || !strings.HasSuffix(message, parseError.Error()) {
		return message
	}
	return strings.TrimSuffix(message, parseError.Error()) + value.JSONError([]byte(raw), parseError)
}

func (c *command) log(text string) { fmt.Fprintln(c.config.Output, text) }

func activeSpace(s *store.Store) (string, error) {
	if v := trim(os.Getenv("WORKSPACE_MEMORY_SPACE")); v != "" {
		return store.NormalizeSpace(v), nil
	}
	state, err := readObject(filepath.Join(s.StateRoot, "context-db", ".workspace-memory.json"))
	if err != nil {
		return "", err
	}
	if v, ok := state["activeSpace"].(string); ok && trim(v) != "" {
		return store.NormalizeSpace(v), nil
	}
	return "default", nil
}

func (c *command) storage() (string, error) {
	if c.queryOnly {
		return c.s.QueryStorage(c.ctx)
	}
	return c.s.StorageSelection(c.ctx)
}

func (c *command) spaces(argv []string) error {
	if len(argv) < 2 || rootLower(argv[1]) != "list" {
		return usage("Usage: memo space list")
	}
	root := c.contextRoot(true)
	entries, err := os.ReadDir(filepath.Join(root, "sessions"))
	if os.IsNotExist(err) {
		c.log("(none)")
		return nil
	}
	if err != nil {
		return err
	}
	spaces := []string{}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), sessionPrefix) {
			spaces = append(spaces, strings.TrimPrefix(entry.Name(), sessionPrefix))
		}
	}
	if len(spaces) == 0 {
		c.log("(none)")
		return nil
	}
	sort.Strings(spaces)
	for _, space := range spaces {
		marker := " "
		if space == store.SanitizeSpace(c.space) {
			marker = "*"
		}
		c.log(marker + " " + space)
	}
	return nil
}

func (c *command) contextRoot(preferLegacy bool) string {
	root := filepath.Join(c.s.StateRoot, "context-db")
	legacy := filepath.Join(c.s.WorkspaceRoot, "memory", "context-db")
	if preferLegacy && exists(legacy) && !exists(root) {
		return legacy
	}
	return root
}

// runSanitize forwards JS callers to the single Go ingress sanitizer. It reads
// UTF-8 text from stdin and emits a JSON envelope for both accept and refusal.
func runSanitize(config Config, args []string) error {
	allowEmpty := false
	target := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--allow-empty":
			allowEmpty = true
		case strings.HasPrefix(arg, "--target="):
			target = strings.TrimSpace(strings.TrimPrefix(arg, "--target="))
		case arg == "--target":
			if i+1 >= len(args) {
				return usage("--target requires a value")
			}
			i++
			target = strings.TrimSpace(args[i])
		case arg == "--json":
			// JSON is always emitted for thin forwarding.
		default:
			return usage("Unknown sanitize option: " + arg)
		}
	}
	input := config.Input
	if input == nil {
		input = os.Stdin
	}
	raw, err := io.ReadAll(input)
	if err != nil {
		return err
	}
	result, sanitizeErr := safety.SanitizeIngress(string(raw), safety.Options{AllowEmpty: allowEmpty, Target: target, TargetPresent: target != ""})
	if sanitizeErr != nil {
		id, reason := "", sanitizeErr.Error()
		var refusal *safety.Refusal
		if errors.As(sanitizeErr, &refusal) {
			id, reason = refusal.ID, refusal.Reason
		}
		_ = writeSanitizeJSON(config.Output, map[string]any{
			"ok": false, "code": "AIOS_MEMO_UNSAFE_CONTENT", "id": id, "reason": reason, "detail": sanitizeErr.Error(),
		})
		return sanitizeErr
	}
	redactions := result.Redactions
	if redactions == nil {
		redactions = []safety.Redaction{}
	}
	return writeSanitizeJSON(config.Output, map[string]any{
		"ok": true, "id": "ok", "reason": "", "text": result.Text, "redactions": redactions,
	})
}

func writeSanitizeJSON(w io.Writer, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, string(encoded)+"\n")
	return err
}
