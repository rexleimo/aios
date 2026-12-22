package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/galaxy"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func runQuery(ctx context.Context, data *store.Store, name string, values options, output io.Writer) error {
	input := contextdb.Record{"project": values.text("project"), "sessionId": values.text("session")}
	var result contextdb.Record
	var err error
	switch name {
	case "context:pack":
		return contextPack(ctx, data, values, output)
	case "genealogy:serve":
		return galaxy.Run(ctx, data, map[string]any(values), output)
	case "search":
		input["limit"] = values.limit("limit", 20)
		input["query"] = values.text("query")
		input["role"] = values.text("role")
		input["kinds"] = values.csv("kinds", ",")
		input["refs"] = values.csv("refs", ",")
		input["statuses"] = values.csv("statuses", ",")
		input["semantic"] = values.enabled("semantic")
		input["explain"] = values.enabled("explain")
		switch strings.ToLower(strings.TrimSpace(values.text("scope"))) {
		case "checkpoints":
			result, err = query.SearchCheckpoints(ctx, data, input)
		case "all":
			input["scope"] = "all"
			result, err = query.SearchMemory(ctx, data, input)
		default:
			result, err = query.SearchEvents(ctx, data, input)
		}
	case "recall:sessions":
		input["query"] = values.text("query")
		input["excludeSessionId"] = values.text("exclude-session")
		input["limit"] = values.limit("limit", 3)
		input["explainScore"] = values.enabled("explain-score")
		if limit, ok := values.number("highlight-limit"); ok {
			input["highlightLimit"] = limit
		}
		result, err = query.RecallSessions(ctx, data, input)
	case "genealogy":
		input["project"] = project(values.text("project"))
		input["limit"] = values.limit("limit", 40)
		input["includeEvents"] = values.enabled("include-events")
		input["eventsPerSession"] = values.limit("events-per-session", 20)
		result, err = query.Genealogy(ctx, data, input)
	case "timeline":
		input["limit"] = values.limit("limit", 50)
		result, err = query.Timeline(ctx, data, input)
	case "event:get":
		var eventID string
		eventID, err = values.required("id")
		if err == nil {
			result, err = query.GetEvent(ctx, data, contextdb.Record{"eventId": eventID})
		}
	case "transcripts:query":
		result, err = transcriptsQuery(data, values)
	case "transcripts:losses":
		result, err = transcriptLosses(data)
	default:
		return fmt.Errorf("Unknown command: %s\n\n%s", name, usage)
	}
	if err != nil {
		var coded interface{ Code() int }
		if errors.As(err, &coded) {
			return &queryFailure{cause: err, code: coded.Code()}
		}
		return err
	}
	return printJSON(output, result)
}

// modernc appends its numeric result code; Node exposes the SQLite message.
// Retain the driver error and code for callers that inspect error metadata.
type queryFailure struct {
	cause error
	code  int
}

func (e *queryFailure) Error() string {
	return strings.TrimSuffix(e.cause.Error(), fmt.Sprintf(" (%d)", e.code))
}
func (e *queryFailure) Unwrap() error { return e.cause }
func (e *queryFailure) Code() int     { return e.code }

func contextPack(ctx context.Context, data *store.Store, values options, output io.Writer) error {
	sessionID, err := values.required("session")
	if err != nil {
		return err
	}
	file, explicit := values["out"].(string)
	if !explicit {
		absolute := filepath.Join(data.Root, "exports", sessionID+"-context.md")
		file, err = filepath.Rel(data.WorkspaceRoot, absolute)
		if err != nil {
			file = absolute
		}
		file = filepath.ToSlash(file)
	}
	recallStrategy := "smart"
	if strings.TrimSpace(values.text("recall")) == "tail" {
		recallStrategy = "tail"
	}
	input := contextdb.Record{
		"sessionId": sessionID, "eventLimit": values.limit("limit", 30), "outputPath": file,
		"recallStrategy": recallStrategy, "kinds": values.csv("kinds", ","), "refs": values.csv("refs", ","),
		"dedupeEvents":       !values.enabled("no-dedupe"),
		"includeTranscripts": values.enabled("include-transcripts"),
	}
	strategy := strings.ToLower(strings.TrimSpace(values.text("token-strategy")))
	if strategy == "legacy" || strategy == "balanced" || strategy == "aggressive" {
		input["tokenStrategy"] = strategy
	}
	if budget, ok := values.number("token-budget"); ok {
		input["tokenBudget"] = budget
	}
	result, err := packet.Build(ctx, data, input)
	if err != nil {
		return err
	}
	if values.enabled("stdout") {
		_, err = io.WriteString(output, result.Markdown)
		return err
	}
	payload := contextdb.Record{"sessionId": sessionID}
	if result.OutputPath != "" {
		payload["outputPath"] = result.OutputPath
	}
	return printJSON(output, payload)
}
