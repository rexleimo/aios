package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	handoffpkg "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/handoff"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/hygiene"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func Run(ctx context.Context, args []string, output io.Writer) error {
	return RunWithEnvironment(ctx, args, output, nil)
}

// RunWithEnvironment keeps application callers' state/home resolution explicit.
// The parser, validation, index and result projection remain the CLI owners.
func RunWithEnvironment(ctx context.Context, args []string, output io.Writer, env map[string]string) error {
	name, values := parse(args)
	if name == "help" || name == "--help" || name == "-h" {
		_, err := fmt.Fprint(output, usage+"\n")
		return err
	}
	root, err := workspace(values)
	if err != nil {
		return err
	}
	data, err := store.Open(store.Config{Workspace: root, Env: env, IndexFactory: func(path string) (contextdb.Index, error) {
		return sqlite.Open(path)
	}})
	if err != nil {
		return err
	}
	defer data.Close()
	value, handled, err := mutate(ctx, data, name, values)
	if err != nil {
		return err
	}
	if !handled {
		return runQuery(ctx, data, name, values, output)
	}
	return printJSON(output, value)
}

func printJSON(output io.Writer, value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = output.Write(append(encoded, '\n'))
	return err
}

func mutate(ctx context.Context, data *store.Store, name string, values options) (any, bool, error) {
	var result any
	var err error
	switch name {
	case "init":
		var root string
		root, err = data.Ensure(ctx)
		result = contextdb.Record{"ok": true, "workspaceRoot": data.WorkspaceRoot, "dbRoot": root}
	case "session:new":
		input := contextdb.Record{"tags": values.csv("tags", ",")}
		for _, key := range []string{"agent", "project", "goal"} {
			if input[key], err = values.required(key); err != nil {
				return nil, true, err
			}
		}
		if id, ok := values["session-id"].(string); ok {
			input["sessionId"] = id
		}
		result, err = data.CreateSession(ctx, input)
	case "session:latest":
		var agent string
		agent, err = values.required("agent")
		if err == nil {
			var meta contextdb.Record
			meta, err = data.FindLatestSession(ctx, agent, values.text("project"))
			result = contextdb.Record{"session": meta}
		}
	case "event:add":
		input := contextdb.Record{"refs": values.csv("refs", ","), "turn": values.turn()}
		for _, key := range []string{"session", "role"} {
			value, requiredErr := values.required(key)
			if requiredErr != nil {
				return nil, true, requiredErr
			}
			if key == "session" {
				input["sessionId"] = value
			} else {
				input[key] = value
			}
		}
		if text, ok := values["text"].(string); ok {
			input["text"] = text
		} else if file, ok := values["text-file"].(string); ok {
			absolute, pathErr := filepath.Abs(file)
			if pathErr != nil {
				return nil, true, pathErr
			}
			raw, readErr := os.ReadFile(absolute)
			if readErr != nil {
				return nil, true, readErr
			}
			input["text"] = string(raw)
		} else {
			return nil, true, fmt.Errorf("Missing required option --text or --text-file")
		}
		if kind, ok := values["kind"].(string); ok {
			input["kind"] = kind
		}
		if _, exists := input["trustChannel"]; !exists {
			input["trustChannel"] = "cli"
		}
		result, err = data.AppendEvent(ctx, input)
	case "checkpoint":
		result, err = checkpoint(ctx, data, values)
	case "hygiene:status":
		result, err = hygiene.Status(ctx, data)
	case "hygiene:prune-noise":
		result, err = hygiene.PruneNoise(ctx, data, values.enabled("dry-run"))
	case "hygiene:compact":
		result, err = hygiene.Compact(ctx, data, values.enabled("dry-run"))
	case "index:rebuild":
		result, err = data.RebuildIndex(ctx)
	case "index:sync":
		result, err = syncIndex(ctx, data, values)
	case "handoff:write":
		result, err = handoffWrite(data, values)
	case "handoff:read":
		var session string
		session, err = values.required("session")
		if err == nil {
			result, err = handoffpkg.Read(data.Root, session)
		}
	case "handoff:claim":
		result, err = handoffClaim(data, values)
	case "handoff:claim-latest":
		result, err = handoffClaimLatest(data, values)
	case "handoff:supersede":
		var session, by string
		session, err = values.required("session")
		by = values.text("by")
		if err == nil {
			result, err = handoffpkg.Supersede(data.Root, session, by)
		}
	case "transcripts:sync":
		result, err = transcriptsSync(ctx, data, values)
	default:
		return nil, false, nil
	}
	return result, true, err
}
