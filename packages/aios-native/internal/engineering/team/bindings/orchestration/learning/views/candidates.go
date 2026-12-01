package views

import (
	"context"
	"errors"
	"io"
	"math"
	"strings"
	"time"

	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views/readers"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type ProviderInfo struct {
	Agent         string
	TeamSupported bool
	Choices       []string
}

// Registry supplies source registry facts; Team owns provider fallback policy.
type Registry interface {
	learning.Registry
	Provider(context.Context, string) (ProviderInfo, error)
}
type Operations struct {
	Context   *executioncontext.Context
	Registry  Registry
	Now       func() time.Time
	CacheNow  func() time.Time
	WatchLoop status.Loop
	Watchdog  func(context.Context, j.Value) (j.Value, error)
	// WatchdogObservations returns only Git age and process activity facts. Team
	// collects filesystem signals; Execution retains process handling and liveness.
	WatchdogObservations func(context.Context, j.Value) (j.Value, error)
	EnforcerOutput       io.Writer
	EnforcerWait         func(context.Context, time.Duration) error
	EnforcerTelemetry    func(context.Context, j.Value) error
	artifacts            artifactCache
	files                readers.Cache
}

var _ application.OperationsPort = (*Operations)(nil)

func (o *Operations) ValidateProvider(ctx context.Context, raw string) error {
	if o.Registry == nil {
		return errors.New("canonical Team operations provider registry binding unavailable")
	}
	info, err := o.Registry.Provider(ctx, strings.ToLower(text(j.Str(raw))))
	if err != nil {
		return err
	}
	if info.TeamSupported && info.Agent != "" {
		return nil
	}
	if len(info.Choices) == 0 {
		return errors.New("canonical Team operations provider choices unavailable")
	}
	return errors.New("--provider must be one of: " + strings.Join(info.Choices, ", "))
}

func (o *Operations) provider(ctx context.Context, value j.Value) (string, string, error) {
	if o.Registry == nil {
		return "", "", errors.New("canonical Team operations provider registry binding unavailable")
	}
	provider := strings.ToLower(text(value))
	info, err := o.Registry.Provider(ctx, provider)
	if err != nil {
		return "", "", err
	}
	if !info.TeamSupported || info.Agent == "" {
		provider = "codex"
		info, err = o.Registry.Provider(ctx, provider)
		if err != nil {
			return "", "", err
		}
		if !info.TeamSupported || info.Agent == "" {
			return "", "", errors.New("canonical Team operations default provider registry entry unavailable")
		}
	}
	return provider, info.Agent, nil
}
func (o *Operations) candidateState(ctx context.Context, session, provider, agent string, limit int) (j.Value, error) {
	if o.Context == nil {
		return j.Value{}, errors.New("canonical ContextDB operations path owner unavailable")
	}
	if err := o.Context.Open(); err != nil {
		return j.Value{}, err
	}
	data := o.Context.Data
	selection, err := o.selectSession(ctx, data, session, provider, agent)
	if err != nil {
		return j.Value{}, err
	}
	state := j.Obj(j.Field("selection", j.Obj(j.Field("sessionId", j.Str(selection.Session)), j.Field("provider", j.Str(selection.Provider)), j.Field("agent", j.Str(selection.Agent)), j.Field("source", j.Str(selection.Source)))), j.Field("session", j.Value{Kind: j.Null}), j.Field("latestSkillCandidate", j.Value{Kind: j.Null}), j.Field("recentSkillCandidates", j.Arr()))
	if selection.Session == "" {
		return state, nil
	}
	paths := data.SessionPaths(selection.Session)
	meta := o.files.JSON(paths.Meta)
	state.Set("session", meta)
	latest, items, err := o.candidateArtifacts(ctx, data, selection.Session, limit)
	if err != nil {
		return j.Value{}, err
	}
	state.Set("latestSkillCandidate", latest)
	state.Set("recentSkillCandidates", j.Arr(items...))
	return state, nil
}
func number(value j.Value) float64 {
	if value.Kind == j.Number && !math.IsNaN(value.Num) && !math.IsInf(value.Num, 0) {
		return math.Max(0, math.Floor(value.Num))
	}
	return 0
}
func nullable(value j.Value) j.Value {
	if normalized := text(value); normalized != "" {
		return j.Str(normalized)
	}
	return j.Value{Kind: j.Null}
}
func candidateRecord(value j.Value) j.Value {
	out := j.Obj()
	for _, key := range []string{"skillId", "scope", "failureClass", "lessonKind"} {
		out.Set(key, nullable(value.Get(key)))
	}
	out.Set("lessonCount", j.Num(number(value.Get("lessonCount"))))
	for _, key := range []string{"reviewMode", "reviewStatus", "sourceDraftTargetId", "sourceArtifactPath", "artifactPath", "patchHint"} {
		out.Set(key, nullable(value.Get(key)))
	}
	return out
}

func (o *Operations) Candidates(ctx context.Context, action string, raw j.Value) (application.OperationResult, error) {
	if err := ctx.Err(); err != nil {
		return application.OperationResult{}, err
	}
	if action != "list" && action != "export" {
		return application.OperationResult{}, errors.New("team skill-candidates action must be one of: list, export")
	}
	provider, agent, err := o.provider(ctx, raw.Get("provider"))
	if err != nil {
		return application.OperationResult{}, err
	}
	draft := text(raw.Get("draftId"))
	options := operations.StatusSkillOptions(j.Obj(j.Field("showSkillCandidates", j.Bool(true)), j.Field("requestedSkillCandidateLimit", raw.Get("skillCandidateLimit")), j.Field("skillCandidateView", j.Str("detail")), j.Field("draftId", j.Str(draft))))
	limit := int(options.Get("skillCandidateLimit").Num)
	options.Set("limit", j.Num(float64(limit)))
	options.Set("draftId", j.Str(draft))
	options.Set("standalone", j.Bool(true))
	session := text(j.First(raw.Get("sessionId"), raw.Get("resumeSessionId"), j.Str("")))
	state, err := o.candidateState(ctx, session, provider, agent, limit)
	if err != nil {
		return application.OperationResult{}, err
	}
	state = reporting.CandidateFilter(state, draft)
	selected := text(state.Get("selection").Get("sessionId"))
	if selected == "" {
		selected = text(state.Get("session").Get("sessionId"))
	}
	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	items := reporting.CandidateItems(state, options)
	result := j.Obj(j.Field("schemaVersion", j.Num(1)))
	artifact := j.Value{Kind: j.Null}
	if action == "export" {
		options.Set("outputPath", raw.Get("outputPath"))
		artifact, err = (reporting.CandidateExporter{Root: o.Context.Data.WorkspaceRoot, Now: now}).Export(ctx, state, options)
		if err != nil {
			return application.OperationResult{}, err
		}
	}
	result.Set("generatedAt", j.Str(now().UTC().Format("2006-01-02T15:04:05.000Z")))
	result.Set("provider", j.Str(provider))
	result.Set("sessionId", nullable(j.Str(selected)))
	result.Set("draftId", nullable(j.Str(draft)))
	result.Set("skillCandidateLimit", j.Num(float64(limit)))
	result.Set("candidateCount", j.Num(float64(len(items))))
	code := 0
	output := ""
	if action == "list" {
		records := []j.Value{}
		for _, item := range items {
			records = append(records, candidateRecord(item))
		}
		result.Set("candidates", j.Arr(records...))
		output = reporting.CandidateDetails(state, options) + "\n"
		if selected == "" {
			code = 1
		}
	} else {
		exported := artifact.Get("artifactPath").Truthy()
		message := "Skill candidate patch template export skipped: no session selected."
		if exported {
			message = "Skill candidate patch template artifact: " + artifact.Get("artifactPath").Text
		} else {
			code = 1
		}
		result.Set("exported", j.Bool(exported))
		result.Set("requestedOutputPath", nullable(raw.Get("outputPath")))
		result.Set("artifactPath", j.First(artifact.Get("artifactPath"), j.Value{Kind: j.Null}))
		result.Set("message", j.Str(message))
		output = message
	}
	if value := raw.Get("json"); value.Kind == j.Boolean && value.Bool {
		encoded, err := j.Stringify(result, 2)
		if err != nil {
			return application.OperationResult{}, err
		}
		output = string(encoded)
	}
	return application.OperationResult{ExitCode: code, Result: result, Output: output + "\n"}, nil
}
