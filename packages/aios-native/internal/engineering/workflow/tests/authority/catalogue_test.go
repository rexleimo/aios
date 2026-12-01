package authority_test

import (
	"context"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestCatalogueAndRecipePreviewContracts(t *testing.T) {
	h, peer := fixture.Observed(t)
	ctx := context.Background()
	sourceRoot := peer.RepoRoot

	raw, err := workflow.BuildAgentCatalogue(ctx, workflow.AgentCatalogueRequest{SourceRoot: sourceRoot, EvidenceRoot: peer.Root})
	if err != nil {
		t.Fatal(err)
	}
	catalogue, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	agents := p.List(catalogue.Get("agents"))
	hasPlanner, hasSecurity := false, false
	for _, agent := range agents {
		switch p.S(agent.Get("role")) {
		case "planner":
			hasPlanner = true
		case "security-reviewer":
			hasSecurity = true
		}
	}
	peer.Assert(t, "agent-catalogue-structure", len(agents) > 0 && hasPlanner && hasSecurity, p.Object("agentCount", len(agents), "hasPlanner", hasPlanner, "hasSecurity", hasSecurity))

	input := workflow.RecipeRequest{
		SourceRoot:   sourceRoot,
		EvidenceRoot: peer.Root,
		GeneratedAt:  "2026-11-28T00:00:00.000Z",
		WorkflowID:   "adaptive-software-delivery",
		Task:         "Owned dry run",
	}
	raw, err = h.ListWorkflowRecipes(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	recipes, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	list := p.List(recipes.Get("recipes"))
	foundAdaptive, foundGovernance := false, false
	for _, recipe := range list {
		switch p.S(recipe.Get("workflowId")) {
		case "adaptive-software-delivery":
			foundAdaptive = recipe.Get("runtimeManaged").Truthy() && recipe.Get("liveReady").Truthy() && p.S(recipe.Get("source")) == "rex-harness" && len(p.List(recipe.Get("stages"))) > 0
		case "ecc-uplift-governed":
			foundGovernance = !recipe.Get("liveReady").Truthy() && len(p.List(recipe.Get("blockers"))) > 0
		}
	}
	peer.Assert(t, "recipe-list-contract", p.S(recipes.Get("kind")) == "aios.workflow-recipe.v1" && p.S(recipes.Get("generatedAt")) == "2026-11-28T00:00:00.000Z" && foundAdaptive && foundGovernance, recipes.Get("summary"))

	raw, err = h.PreviewWorkflow(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	peer.Assert(t, "recipe-preview-contract", p.S(preview.Get("workflowId")) == "adaptive-software-delivery" && p.S(preview.Get("task")) == "Owned dry run" && p.Trim(preview.Get("runId")) != "" && len(p.List(preview.Get("stages"))) > 0, preview)
}
