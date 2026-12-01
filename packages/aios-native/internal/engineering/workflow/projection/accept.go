package projection

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (e Engine) current(ctx context.Context, command j.Value) (j.Value, error) {
	presented, err := e.Call(ctx, "workflow.find", p.Object("activationId", command.Get("activationId")))
	if err != nil {
		return j.Value{}, err
	}
	if !p.Equal(presented.Get("command"), command) {
		return j.Value{}, fmt.Errorf("Provider command does not match stored activation command")
	}
	return presented, nil
}
func (e Engine) Manual(ctx context.Context, options j.Value) (j.Value, error) {
	return e.locked(ctx, func() (j.Value, error) {
		for _, key := range []string{"activationId", "commandToken", "evidenceKind", "evidenceRef"} {
			if p.Has(options, "evidence") && (key == "evidenceKind" || key == "evidenceRef") {
				continue
			}
			if !options.Get(key).Truthy() {
				return j.Value{}, fmt.Errorf("plan capability-evidence requires --activation, --command-token, --evidence-kind, and --evidence-ref")
			}
		}
		presented, err := e.Call(ctx, "workflow.find", p.Object("activationId", options.Get("activationId")))
		if err != nil {
			return j.Value{}, err
		}
		command := presented.Get("command")
		if !command.Get("executionToken").Truthy() || p.S(command.Get("executionToken")) != p.S(options.Get("commandToken")) {
			return j.Value{}, fmt.Errorf("rex capability evidence requires the current Command token")
		}
		if p.S(command.Get("provider").Get("kind")) == "agent" {
			return j.Value{}, fmt.Errorf("Agent Provider evidence requires a validated native Handoff")
		}
		payload := p.Object("schemaVersion", 1, "activationId", options.Get("activationId"), "evidence", j.Arr(p.Object("kind", options.Get("evidenceKind"), "refs", j.Arr(options.Get("evidenceRef")))))
		if p.Has(options, "evidence") {
			payload.Set("evidence", options.Get("evidence"))
		}
		for _, key := range []string{"testabilityDecision", "requirementsDecision", "wayfinderArtifact", "planningArtifact"} {
			if p.Has(options, key) {
				payload.Set(key, options.Get(key))
			}
		}
		return e.accept(ctx, presented, command, payload)
	})
}
func (e Engine) Ingest(ctx context.Context, command j.Value, output, origin string) (j.Value, error) {
	if !p.Includes("skill|agent", origin) || origin != p.S(command.Get("provider").Get("kind")) {
		return j.Value{}, fmt.Errorf("Provider completion origin must match the current Command Provider kind")
	}
	return e.locked(ctx, func() (j.Value, error) {
		presented, err := e.current(ctx, command)
		if err != nil {
			return j.Value{}, err
		}
		if p.S(command.Get("provider").Get("kind")) == "agent" {
			if err := e.State.CheckReplay(command); err != nil {
				return j.Value{}, err
			}
			handoff, err := provider.Agent(output, command)
			if err != nil {
				return j.Value{}, err
			}
			record := p.Object("schemaVersion", 1, "kind", "aios.rex-agent-handoff.v1", "activationId", command.Get("activationId"), "capabilityId", command.Get("capabilityId"), "stageId", command.Get("stageId"), "provider", command.Get("provider"), "handoff", handoff, "recordedAt", e.now())
			ref, err := e.State.Publish(p.S(command.Get("activationId")), "agent", record)
			if err != nil {
				return j.Value{}, err
			}
			refs := p.StringList(j.Arr(append([]j.Value{j.Str(ref)}, p.List(handoff.Get("evidenceRefs"))...)...))
			evidence := j.Arr(p.Object("kind", "specialist-scope-recorded", "refs", refs))
			if p.S(handoff.Get("status")) == "pass" {
				evidence.Items = append(evidence.Items, p.Object("kind", "specialist-verdict-recorded", "refs", refs))
			}
			result, err := e.accept(ctx, presented, command, p.Object("evidence", evidence))
			if err != nil {
				return j.Value{}, err
			}
			reason := ""
			if p.S(handoff.Get("status")) != "pass" {
				reason = "agent-status-" + p.S(handoff.Get("status"))
			}
			return p.Object("ingested", true, "kind", "agent-handoff", "reason", reason, "handoff", handoff, "artifact", p.Object("record", record, "path", e.State.Path(".aios", "evidence", "agent-providers", p.S(command.Get("activationId"))+".json"), "ref", ref), "evidence", evidence, "result", result), nil
		}
		payload, err := e.ParseSkill(ctx, output, p.S(command.Get("activationId")), p.S(command.Get("capabilityId")))
		if err != nil {
			return j.Value{}, err
		}
		if payload.Nullish() {
			return p.Object("kind", "evidence-envelope", "ingested", false, "reason", "missing-envelope", "envelope", nil, "result", nil), nil
		}
		result, err := e.accept(ctx, presented, command, payload)
		if err != nil {
			return j.Value{}, err
		}
		return p.Object("kind", "evidence-envelope", "ingested", true, "reason", "", "envelope", payload, "result", result), nil
	})
}
func (e Engine) ParseSkill(ctx context.Context, output, activation, capability string) (j.Value, error) {
	value, err := provider.SkillEnvelope(output, activation, capability)
	if err != nil || value.Nullish() {
		return value, err
	}
	artifactPayload := j.Obj()
	for _, key := range []string{"wayfinderArtifact", "planningArtifact"} {
		if p.Has(value, key) {
			artifactPayload.Set(key, value.Get(key))
		}
	}
	artifacts, _, err := e.artifacts(ctx, p.Object("capabilityId", capability), artifactPayload)
	if err != nil {
		return j.Value{}, err
	}
	evidence, err := provider.Evidence(value.Get("evidence"))
	if err != nil {
		return j.Value{}, err
	}
	out := p.Object("schemaVersion", 1, "activationId", value.Get("activationId"), "evidence", evidence)
	if p.Has(value, "testabilityDecision") {
		out.Set("testabilityDecision", value.Get("testabilityDecision"))
	}
	if p.Has(value, "requirementsDecision") {
		normalized, e := e.Call(ctx, "artifact.normalize", p.Object("artifactType", "requirements", "artifact", value.Get("requirementsDecision")))
		if e != nil {
			return j.Value{}, e
		}
		out.Set("requirementsDecision", normalized)
	}
	for _, key := range artifacts.Keys() {
		out.Set(key, artifacts.Get(key))
	}
	return out, nil
}
func (e Engine) artifacts(ctx context.Context, command, payload j.Value) (j.Value, j.Value, error) {
	artifacts := j.Obj()
	options := j.Obj()
	capability := p.S(command.Get("capabilityId"))
	for _, entry := range []struct{ field, kind string }{{"requirementsDecision", "requirements"}, {"testabilityDecision", "testability"}, {"wayfinderArtifact", "wayfinder"}, {"planningArtifact", "planning"}} {
		raw := payload.Get(entry.field)
		if raw.Kind == j.Undefined {
			if entry.kind == "wayfinder" && capability == "software.navigation.wayfind" || entry.kind == "planning" && capability == "software.planning.sequence" {
				return j.Value{}, j.Value{}, fmt.Errorf("current capability requires %s", entry.field)
			}
			continue
		}
		if entry.kind == "wayfinder" && capability != "software.navigation.wayfind" || entry.kind == "planning" && capability != "software.planning.sequence" {
			return j.Value{}, j.Value{}, fmt.Errorf("capability artifact does not match the current capability")
		}
		normalized, err := e.Call(ctx, "artifact.normalize", p.Object("artifactType", entry.kind, "artifact", raw))
		if err != nil {
			return j.Value{}, j.Value{}, err
		}
		if entry.kind == "wayfinder" && p.S(normalized.Get("status")) != "complete" {
			return j.Value{}, j.Value{}, fmt.Errorf("Wayfinder capability requires a complete artifact before advancing")
		}
		if entry.kind == "planning" && !p.Includes("ready|complete", p.S(normalized.Get("status"))) {
			return j.Value{}, j.Value{}, fmt.Errorf("Planning capability requires a ready or complete artifact before advancing")
		}
		if entry.kind == "wayfinder" || entry.kind == "planning" {
			artifacts.Set(entry.field, normalized)
		} else {
			options.Set(entry.field, normalized)
		}
	}
	return artifacts, options, nil
}
func (e Engine) accept(ctx context.Context, presented, command, payload j.Value) (j.Value, error) {
	if !p.Equal(presented.Get("command"), command) {
		return j.Value{}, fmt.Errorf("Provider command does not match stored activation command")
	}
	artifacts, options, err := e.artifacts(ctx, command, payload)
	if err != nil {
		return j.Value{}, err
	}
	journal, err := e.commit(ctx, presented, command, payload, artifacts, options, "capability")
	if err != nil {
		return j.Value{}, err
	}
	return e.publish(journal)
}
func (e Engine) commit(ctx context.Context, presented, command, payload, artifacts, options j.Value, view string) (j.Value, error) {
	workflow := presented.Get("workflow")
	if err := e.State.CheckReplay(command); err != nil {
		return j.Value{}, err
	}
	expected, err := e.Call(ctx, "workflow.expected-command", p.Object("workflow", workflow))
	if err != nil {
		return j.Value{}, err
	}
	evidence, err := e.Call(ctx, "evidence.validate", p.Object("command", command, "evidence", payload.Get("evidence"), "expectedScenarioCommand", expected))
	if err != nil {
		return j.Value{}, err
	}
	catalog, err := e.Call(ctx, "catalog.get", j.Obj())
	if err != nil {
		return j.Value{}, err
	}
	options.Set("providerBindings", catalog.Get("rexNativeProviderBindings"))
	if e.RecordedAt != "" {
		options.Set("now", e.date())
	}
	advanced, err := e.Call(ctx, "workflow.advance", p.Object("workflow", workflow, "evidence", evidence, "options", options))
	if err != nil {
		return j.Value{}, err
	}
	candidate := advanced.Get("workflow")
	if candidate.Kind != j.Object || p.S(candidate.Get("kind")) != "rex.software-workflow-activation.v1" {
		return j.Value{}, fmt.Errorf("external Rex workflow advance response is invalid")
	}
	candidate, err = provider.BindWorkflow(candidate, catalog.Get("rexNativeProviderBindings"))
	if err != nil {
		return j.Value{}, err
	}
	if !p.Has(advanced, "blockedReason") {
		candidate = seal(candidate)
	}
	return e.persist(ctx, "hosted-evidence", workflow, candidate, p.Object("projectionKind", view, "activationId", command.Get("activationId"), "inputCommandFingerprint", p.Hash(p.Bytes(command, 0)), "consumedTokenFingerprint", p.Hash([]byte(p.S(command.Get("executionToken")))), "advanced", advanced, "artifacts", artifacts, "evidence", evidence))
}
