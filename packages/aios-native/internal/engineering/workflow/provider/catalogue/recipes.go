package catalogue

import (
	"fmt"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func role(stage j.Value) string {
	capability := p.S(stage.Get("capabilityId"))
	if capability == "software.review.specialist" && p.S(stage.Get("selector")) == "risk-domain" {
		return "risk-selected-specialist"
	}
	if p.Includes("software.testing.tdd|software.testing.strict-tdd", capability) {
		switch p.S(stage.Get("recipeStageId")) {
		case "green":
			return "implementer"
		case "refactor":
			return "code-reviewer"
		}
	}
	return map[string]string{"software.requirements.clarify": "planner", "software.design.resolve": "architect", "software.planning.sequence": "planner", "software.testing.design": "tdd-guide", "software.testing.tdd": "tdd-guide", "software.testing.strict-tdd": "tdd-guide", "software.testing.hardening": "implementer", "software.debug.root-cause": "build-error-resolver", "software.implementation.minimize": "implementer", "software.implementation.execute": "implementer", "software.review.standards-spec": "code-reviewer", "software.review.specialist": "security-reviewer", "software.navigation.wayfind": "planner"}[capability]
}
func governance() j.Value {
	stages := j.Arr()
	for _, item := range []struct{ id, role, mode, group string }{{"plan", "planner", "sequential", ""}, {"client-surface", "client-surface-reviewer", "parallel", "governance"}, {"install-governance", "install-governance-reviewer", "parallel", "governance"}, {"interception", "interception-reviewer", "parallel", "governance"}, {"security", "security-reviewer", "parallel", "governance"}, {"evidence-audit", "evidence-auditor", "sequential", ""}} {
		stage := p.Object("id", item.id, "agentRole", item.role, "mode", item.mode)
		if item.group != "" {
			stage.Set("group", j.Str(item.group))
		}
		stages.Items = append(stages.Items, stage)
	}
	gates := j.Arr()
	for _, entry := range gateDefinitions {
		gates.Items = append(gates.Items, j.Str(entry.id))
	}
	return p.Object("workflowId", "ecc-uplift-governed", "trigger", "orchestrate ecc-uplift", "description", "Borrow ECC capabilities with anti-RTK evidence gates across client, install, interception, security, and claim audit.", "stages", stages, "qualityGates", gates)
}
func Definitions(external j.Value) j.Value {
	recipes := j.Arr()
	for _, recipe := range p.List(external.Get("workflowRecipes")) {
		stages := j.Arr()
		for _, stage := range p.List(recipe.Get("stages")) {
			stage.Set("agentRole", j.Str(role(stage)))
			stages.Items = append(stages.Items, stage)
		}
		recipe.Set("stages", stages)
		recipe.Set("source", j.Str("rex-harness"))
		recipes.Items = append(recipes.Items, recipe)
	}
	return recipes
}
func Recipes(root, evidenceRoot, generatedAt string, external j.Value, supplied ...j.Value) (j.Value, error) {
	if evidenceRoot == "" {
		evidenceRoot = root
	}
	if generatedAt == "" {
		generatedAt = p.Now()
	}
	catalogue := p.Of(nil)
	var err error
	if len(supplied) > 0 && supplied[0].Truthy() {
		catalogue = supplied[0]
	} else {
		catalogue, err = Build(root, evidenceRoot)
		if err != nil {
			return j.Value{}, err
		}
	}
	recipes := Definitions(external)
	recipes.Items = append(recipes.Items, governance())
	blockedIDs := j.Arr()
	for index, recipe := range recipes.Items {
		managed := recipe.Get("runtimeManaged").Truthy()
		stages, blockers := j.Arr(), j.Arr()
		for _, stage := range p.List(recipe.Get("stages")) {
			agent := p.Of(nil)
			for _, candidate := range catalogue.Get("agents").Items {
				if p.S(candidate.Get("role")) == p.S(stage.Get("agentRole")) {
					agent = candidate
					break
				}
			}
			id := p.S(agent.Get("agentId"))
			lifecycle := p.S(p.Or(agent.Get("lifecycleState"), "missing"))
			enabled := agent.Get("workflowEnabled").Truthy()
			stage.Set("agentId", j.Str(id))
			stage.Set("agentLifecycleState", j.Str(lifecycle))
			stage.Set("workflowEnabled", j.Bool(enabled))
			stages.Items = append(stages.Items, stage)
			if !managed && !enabled {
				if id == "" {
					id = p.S(stage.Get("agentRole"))
				}
				blockers.Items = append(blockers.Items, j.Str(p.S(stage.Get("id"))+" requires "+id+" to be smoke-verified before live workflow"))
			}
		}
		gates := j.Arr()
		if !managed {
			gates, err = qualityGates(root, evidenceRoot)
			if err != nil {
				return j.Value{}, err
			}
			for _, gate := range gates.Items {
				if p.S(gate.Get("status")) != "verified" {
					blockers.Items = append(blockers.Items, j.Str("quality gate "+p.S(gate.Get("gate"))+" requires verified evidence: "+p.S(j.First(gate.Get("missing"), gate.Get("validator")))))
				}
			}
		}
		ready := managed || len(blockers.Items) == 0
		if !ready {
			blockedIDs.Items = append(blockedIDs.Items, recipe.Get("workflowId"))
		}
		recipe.Set("stages", stages)
		recipe.Set("qualityGateEvidence", gates)
		recipe.Set("liveReady", j.Bool(ready))
		recipe.Set("blockers", blockers)
		recipes.Items[index] = recipe
	}
	return p.Object("schemaVersion", 1, "kind", "aios.workflow-recipe.v1", "generatedAt", generatedAt, "policy", "workflow-recipes-require-agent-catalogue-evidence", "summary", p.Object("totalRecipes", len(recipes.Items), "liveReadyRecipes", len(recipes.Items)-len(blockedIDs.Items), "blockedRecipes", len(blockedIDs.Items), "blockedWorkflowIds", blockedIDs), "recipes", recipes), nil
}
func Registry(external j.Value) j.Value {
	recipes := Definitions(external)
	recipes.Items = append(recipes.Items, governance())
	return recipes
}
func Summary(recipes j.Value) j.Value {
	ids := j.Arr()
	for _, recipe := range p.List(recipes) {
		if !recipe.Get("liveReady").Truthy() {
			ids.Items = append(ids.Items, recipe.Get("workflowId"))
		}
	}
	return p.Object("totalRecipes", len(p.List(recipes)), "liveReadyRecipes", len(p.List(recipes))-len(ids.Items), "blockedRecipes", len(ids.Items), "blockedWorkflowIds", ids)
}
func Preview(report j.Value, id, task string) (j.Value, error) {
	if id == "" {
		id = "adaptive-software-delivery"
	}
	recipe := p.Of(nil)
	for _, item := range report.Get("recipes").Items {
		if p.S(item.Get("workflowId")) == id {
			recipe = item
			break
		}
	}
	if recipe.Nullish() {
		return j.Value{}, fmt.Errorf("unknown workflow recipe: %s", id)
	}
	managed := recipe.Get("runtimeManaged").Truthy()
	stages := j.Arr()
	for _, stage := range p.List(recipe.Get("stages")) {
		status := "blocked"
		required := p.Of([]string{"structured-handoff", "aios-managed-runner-metrics", "claim-evidence-ref"})
		if managed {
			status = "conditional"
			required = stage.Get("requiredEvidence")
		} else if stage.Get("workflowEnabled").Truthy() {
			status = "ready"
		}
		stage.Set("status", j.Str(status))
		stage.Set("evidenceRequired", required)
		stages.Items = append(stages.Items, stage)
	}
	blockers, gates, gateEvidence := recipe.Get("blockers"), recipe.Get("qualityGates"), recipe.Get("qualityGateEvidence")
	status, next := "ready", "rerun with --apply to start managed orchestration"
	if managed {
		blockers, gates, gateEvidence = j.Arr(), j.Arr(), j.Arr()
		next = "start or resume the rex workflow and execute only its current Command"
	} else if len(blockers.Items) > 0 {
		status = "blocked"
		next = "run agents doctor --strict and record smoke evidence before live execution"
	}
	return p.Object("schemaVersion", 1, "kind", "aios.orchestration-run.v1", "runId", "dry-run-"+lease.Token(), "workflowId", recipe.Get("workflowId"), "task", task, "executionMode", "dry-run", "status", status, "generatedAt", report.Get("generatedAt"), "stages", stages, "qualityGates", gates, "qualityGateEvidence", gateEvidence, "blockers", blockers, "nextAction", next), nil
}
