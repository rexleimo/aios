package team

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"time"
)

// SDK is a closed operation ABI. It never resolves JS modules, exports or code.
func SDK(ctx context.Context, input io.Reader, output io.Writer, app domain.Application) error {
	var request struct {
		Schema    int             `json:"schemaVersion"`
		Op        string          `json:"op"`
		Inputs    json.RawMessage `json:"inputs"`
		Callbacks []string        `json:"callbacks"`
	}
	decoder := json.NewDecoder(input)
	if err := decoder.Decode(&request); err != nil {
		return err
	}
	if request.Schema != 1 {
		return errors.New("collaboration SDK schemaVersion must be 1")
	}
	if len(request.Callbacks) > 0 {
		return callbackSDK(ctx, request.Op, request.Inputs, request.Callbacks, decoder, json.NewEncoder(output), app)
	}
	var result any
	switch request.Op {
	case "todo-enforcer-loop":
		owner, ok := app.Operations.(application.EnforcerPort)
		if !ok {
			return errors.New("canonical Team enforcer operations host unavailable")
		}
		value, err := j.Parse(request.Inputs)
		if err != nil {
			return err
		}
		options := value.Get("options")
		if options.Kind == j.Undefined {
			options = value
		}
		result, err = owner.Enforce(ctx, options)
		if err != nil {
			return err
		}
	case "team-watchdog-signals", "team-watchdog-state", "team-watchdog":
		owner, ok := app.Operations.(application.WatchdogPort)
		if !ok {
			return errors.New("canonical Team watchdog operations host unavailable")
		}
		options, err := j.Parse(request.Inputs)
		if err != nil {
			return err
		}
		switch request.Op {
		case "team-watchdog-signals":
			result, err = owner.WatchdogSignals(ctx, options)
		case "team-watchdog-state":
			result, err = owner.WatchdogState(ctx, options)
		default:
			var value application.OperationResult
			value, err = owner.WatchdogRun(ctx, options)
			result = j.Obj(j.Field("exitCode", j.Num(float64(value.ExitCode))))
		}
		if err != nil {
			return err
		}
	case "team-status":
		owner, ok := app.Operations.(application.StatusPort)
		if !ok {
			return errors.New("canonical Team status operations host unavailable")
		}
		options, err := j.Parse(request.Inputs)
		if err != nil {
			return err
		}
		if strict := options.Get("watch"); strict.Kind == j.Boolean && strict.Bool && !options.Get("json").Bool && !options.Get("exportSkillCandidatePatchTemplate").Bool {
			return errors.New("collaboration SDK watch requires an explicit terminal stream binding")
		}
		value, err := owner.Status(ctx, options)
		if err != nil {
			return err
		}
		result = j.Obj(j.Field("exitCode", j.Num(float64(value.ExitCode))))
	case "team-hud-state":
		owner, ok := app.Operations.(application.HUDPort)
		if !ok {
			return errors.New("canonical Team HUD operations host unavailable")
		}
		options, err := j.Parse(request.Inputs)
		if err != nil {
			return err
		}
		result, err = owner.HUD(ctx, options)
		if err != nil {
			return err
		}
	case "team-history":
		owner, ok := app.Operations.(application.HistoryPort)
		if !ok {
			return errors.New("canonical Team history operations host unavailable")
		}
		options, err := j.Parse(request.Inputs)
		if err != nil {
			return err
		}
		value, err := owner.History(ctx, options)
		if err != nil {
			return err
		}
		result = j.Obj(j.Field("exitCode", j.Num(float64(value.ExitCode))))
	case "skill-candidates-list", "skill-candidates-export":
		if app.Operations == nil {
			return errors.New("canonical Team operations host unavailable")
		}
		options, err := j.Parse(request.Inputs)
		if err != nil {
			return err
		}
		action := "list"
		if request.Op == "skill-candidates-export" {
			action = "export"
		}
		value, err := app.Operations.Candidates(ctx, action, options)
		if err != nil {
			return err
		}
		result = j.Obj(j.Field("exitCode", j.Num(float64(value.ExitCode))), j.Field("result", value.Result))
	case "work", "orchestrate":
		var o domain.Options
		if err := json.Unmarshal(request.Inputs, &o); err != nil {
			return err
		}
		var r domain.Result
		var err error
		if request.Op == "work" {
			r, err = app.Work(ctx, o, nil)
		} else {
			r, err = app.Orchestrate(ctx, o)
		}
		if err != nil {
			return err
		}
		result = r
	case "normalize-work-options":
		raw, parseErr := j.Parse(request.Inputs)
		if parseErr != nil {
			return parseErr
		}
		r, err := domain.NormalizeWorkValue(raw, j.Obj())
		if err != nil {
			return err
		}
		result = r
	case "build-dispatch-plan":
		var p dag.Plan
		if err := json.Unmarshal(request.Inputs, &p); err != nil {
			return err
		}
		if p.Phases == nil {
			var o domain.Options
			if err := json.Unmarshal(request.Inputs, &o); err != nil {
				return err
			}
			var err error
			p, err = dag.Blueprint(dag.BlueprintJSON, o.Blueprint, o.Task, o.Context, o.WorkItems)
			if err != nil {
				return err
			}
		}
		d, err := dag.LocalPlan(p)
		if err != nil {
			return err
		}
		result = d
	case "normalize-iteration":
		var in map[string]any
		if err := text16.Unmarshal(request.Inputs, &in); err != nil {
			return err
		}
		i, err := scheduling.Normalize(in, time.Now())
		if err != nil {
			return err
		}
		result = i
	case "file-policy":
		var in struct {
			Payload           dag.Handoff `json:"payload"`
			Phase             dag.Phase   `json:"phase"`
			Job               dag.Job     `json:"job"`
			CanEditFiles      *bool       `json:"canEditFiles"`
			OwnedPathPrefixes []string    `json:"ownedPathPrefixes"`
			FilesTouched      []string    `json:"filesTouched"`
		}
		if err := json.Unmarshal(request.Inputs, &in); err != nil {
			return err
		}
		// The original finite SDK request exposes flat file-policy DTOs. Keep
		// policy in dag while retaining the existing nested consumer input.
		if in.CanEditFiles != nil {
			in.Phase.Editable = *in.CanEditFiles
			in.Phase.Prefixes = in.OwnedPathPrefixes
			in.Payload.Files = in.FilesTouched
		}
		result = dag.FilePolicy(in.Payload, in.Phase, in.Job)
	default:
		var handled bool
		var err error
		result, handled, err = sdkops.Domain(ctx, request.Op, request.Inputs, journalSDK)
		if err != nil {
			return err
		}
		if !handled {
			return errors.New("unsupported collaboration SDK operation: " + request.Op)
		}
	}
	encoded, err := text16.Marshal(result)
	if err != nil {
		return err
	}
	_, err = output.Write(append(encoded, '\n'))
	return err
}
