package authority_test

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestCatalogueAndRecipePreviewMatchSource(t *testing.T) {
	h, peer := fixture.Observed(t)
	ctx := context.Background()
	sourceRoot := os.Getenv("AIOS_ROOT_DIR")
	fileURL := func(relative string) string {
		return (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(fixture.OracleSourceRoot(), relative))}).String()
	}
	script := "import {buildAgentCatalogue} from " + string(p.Bytes(j.Str(fileURL("scripts/lib/foundation/agents/catalogue.mjs")), 0)) + ";\nimport {listWorkflowRecipes,buildWorkflowDryRun} from " + string(p.Bytes(j.Str(fileURL("scripts/lib/execution/workflows/recipes.mjs")), 0)) + ";\nconst options={rootDir:process.argv[2],evidenceRoot:process.argv[3],generatedAt:'2026-11-28T00:00:00.000Z'};console.log(JSON.stringify({catalogue:await buildAgentCatalogue(options),recipes:await listWorkflowRecipes(options),preview:await buildWorkflowDryRun({...options,workflowId:'adaptive-software-delivery',task:'Owned dry run'})}));\n"
	program := filepath.Join(peer.Root, "catalogue-oracle.mjs")
	if err := os.WriteFile(program, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	command, cleanup, err := process.Start(ctx, process.Spec{Path: os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), Args: []string{program, sourceRoot, peer.Root}, Cwd: peer.Root}, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	err = command.Wait()
	cleanup()
	if err != nil {
		t.Fatalf("canonical source catalogue oracle: %v %s", err, stderr.String())
	}
	oracle, err := j.Parse(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := workflow.BuildAgentCatalogue(ctx, workflow.AgentCatalogueRequest{SourceRoot: sourceRoot, EvidenceRoot: peer.Root})
	if err != nil {
		t.Fatal(err)
	}
	catalogue, _ := j.Parse(raw)
	catalogue.Set("generatedAt", j.Str("2026-11-28T00:00:00.000Z"))
	peer.Assert(t, "agent-catalogue-full-source-projection", p.Equal(catalogue, oracle.Get("catalogue")), p.Object("native", catalogue, "source", oracle.Get("catalogue")))
	input := workflow.RecipeRequest{SourceRoot: sourceRoot, EvidenceRoot: peer.Root, GeneratedAt: "2026-11-28T00:00:00.000Z", WorkflowID: "adaptive-software-delivery", Task: "Owned dry run"}
	raw, err = h.ListWorkflowRecipes(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	recipes, _ := j.Parse(raw)
	peer.Assert(t, "recipe-list-full-source-projection", p.Equal(recipes, oracle.Get("recipes")), p.Object("native", recipes, "source", oracle.Get("recipes")))
	raw, err = h.PreviewWorkflow(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	preview, _ := j.Parse(raw)
	source := oracle.Get("preview")
	source.Set("runId", preview.Get("runId"))
	peer.Assert(t, "recipe-preview-source-projection", p.Equal(preview, source), p.Object("native", preview, "source", source))
}
