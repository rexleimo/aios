package scenario

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	clioptions "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/options"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// The original envelope includes parser and missing-task probes. Preserve the
// actual public errors as observations; never invent a preparation/readiness port.
func (b Bindings) work(ctx context.Context, request Request) (any, error) {
	var options application.Options
	if err := text16.Unmarshal(request.Inputs, &options); err != nil {
		return nil, err
	}
	var probe struct {
		Unknown   []string `json:"unknownOptions"`
		BothFlags bool     `json:"teamBothModeFlags"`
	}
	if err := text16.Unmarshal(request.Inputs, &probe); err != nil {
		return nil, err
	}
	if probe.BothFlags {
		return nil, errors.New("original work boundary also requires actual Harness direct-resume and ComposeTeam MCP dry-run bindings")
	}
	result, workErr := b.Application.Team.Work(ctx, options, nil)
	value := map[string]any{"exitCode": result.ExitCode, "report": result.Report}
	if workErr != nil {
		value["normalizationError"] = workErr.Error()
	}
	if len(probe.Unknown) > 0 {
		parsed, help, parseErr := clioptions.Parse("work", probe.Unknown)
		value["parserOptions"] = parsed
		value["parserHelp"] = help
		if parseErr != nil {
			value["parserError"] = parseErr.Error()
		}
	}
	return value, nil
}

func (b Bindings) command(ctx context.Context, options harness.Options, setup Setup) (result harness.Result, err error) {
	app := b.Harness
	if app.Port == nil {
		host, openErr := bindings.New(bindings.Config{Workspace: setup.Workspace, Installation: setup.Installation, Caller: execution.LaunchContext{CWD: setup.Workspace}})
		if openErr != nil {
			return result, openErr
		}
		defer func() { err = errors.Join(err, host.Close()) }()
		app = host.Application()
	}
	return app.Command(ctx, options)
}

func (b Bindings) teamOperations(ctx context.Context, fixture PreparedCase, setup Setup) (any, error) {
	if b.Direct == nil {
		return nil, errors.New("actual public Team SDK entry required")
	}
	if len(fixture.Operations) == 0 {
		return nil, errors.New("finite Team operation calls are absent")
	}
	results := []map[string]any{}
	for _, raw := range fixture.Operations {
		var request struct {
			Op string `json:"op"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		var output bytes.Buffer
		if request.Op == "todo-enforcer-loop" {
			value, err := runFiniteEnforcer(ctx, raw, setup.Workspace)
			if err != nil {
				return nil, err
			}
			encoded, err := text16.Marshal(value)
			if err != nil {
				return nil, err
			}
			results = append(results, map[string]any{"operation": request.Op, "value": json.RawMessage(encoded)})
			continue
		}
		if err := b.Direct(ctx, bytes.NewReader(raw), &output); err != nil {
			return nil, err
		}
		if !json.Valid(output.Bytes()) {
			return nil, errors.New("actual SDK operation result is not JSON")
		}
		results = append(results, map[string]any{"operation": request.Op, "value": json.RawMessage(output.Bytes())})
	}
	if fixture.HarnessOptions.Subcommand == "dashboard" {
		value, err := b.command(ctx, fixture.HarnessOptions, setup)
		if err != nil {
			return nil, err
		}
		results = append(results, map[string]any{"operation": "harness-dashboard", "value": value})
	}
	return map[string]any{"operations": results}, nil
}
