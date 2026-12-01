package authority_test

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestPublicHookInjectAndStatuslineMatchUnchangedSource(t *testing.T) {
	_, peer := fixture.Observed(t)
	sourceRoot := os.Getenv("AIOS_ROOT_DIR")
	moduleURL := func(relative string) string {
		return (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(fixture.OracleSourceRoot(), relative))}).String()
	}
	payload := p.Object("prompt", "Inspect explicit status", "explicitIntent", "read-only", "cwd", peer.Root, "session_id", "hook-observation")
	script := "import {runUserPromptSubmitHook} from " + string(p.Bytes(j.Str(moduleURL("scripts/lib/foundation/planning/flow/user-prompt-submit.mjs")), 0)) + ";\nimport {runPlanCommand} from " + string(p.Bytes(j.Str(moduleURL("scripts/lib/foundation/planning/ops/cli.mjs")), 0)) + ";\nconst root=process.argv[2],payload=" + string(p.Bytes(payload, 0)) + ";const hook=await runUserPromptSubmitHook({rootDir:root,stdinText:JSON.stringify(payload),client:'OpenCode'});let inject='',statusline='';await runPlanCommand({subcommand:'inject',task:'/single Inspect explicit status',client:'opencode'},{rootDir:root,stdout:{write(x){inject+=x}},stderr:{write(){}}});await runPlanCommand({subcommand:'statusline'},{rootDir:root,stdout:{write(x){statusline+=x}},stderr:{write(){}}});console.log(JSON.stringify({hook:hook.output,inject,statusline}));\n"
	source := peer.Oracle(t, "public-projection-oracle", script, peer.Root)
	var out, stderr bytes.Buffer
	err := cli.Run(context.Background(), []string{"hook-user-prompt", "--client", "OpenCode"}, cli.Config{WorkspaceRoot: peer.Root, InstallationRoot: sourceRoot, Input: bytes.NewReader(p.Bytes(payload, 0)), Output: &out, Error: &stderr})
	if err != nil {
		t.Fatal(stderr.String())
	}
	native := mustParse(t, out.Bytes())
	peer.Assert(t, "P14-public-hook-source-output", p.Equal(native, source.Get("hook")), p.Object("native", native, "source", source.Get("hook")))
	for _, sub := range []string{"inject", "statusline"} {
		out.Reset()
		stderr.Reset()
		args := []string{sub}
		if sub == "inject" {
			args = append(args, "--task", "/single Inspect explicit status", "--client", "opencode")
		}
		err = cli.Run(context.Background(), args, cli.Config{WorkspaceRoot: peer.Root, InstallationRoot: sourceRoot, Input: bytes.NewReader(nil), Output: &out, Error: &stderr})
		if err != nil {
			t.Fatal(stderr.String())
		}
		peer.Assert(t, "public-"+sub+"-source-output", out.String() == p.S(source.Get(sub)), p.Object("native", out.String(), "source", source.Get(sub)))
	}
}
func TestMCPContextLimitUsesActualInactiveProposal(t *testing.T) {
	h, peer := fixture.Observed(t)
	state := fixture.Plan(t, h, "start", p.Object("title", "Bounded MCP proposal", "workItem", "owned-mcp-limit"))
	id := p.S(state.Get("tasks").Items[0].Get("id"))
	for _, name := range []string{"one.go", "two.go"} {
		if err := os.WriteFile(filepath.Join(peer.Root, name), []byte("package fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	input := p.Object("name", "aios_plan_task", "arguments", p.Object("workspace", peer.Root, "task_id", id, "targets", []string{"one.go", "two.go"}, "max_candidates", 1))
	var out, stderr bytes.Buffer
	err := cli.RunMCP(context.Background(), cli.Config{WorkspaceRoot: peer.Root, InstallationRoot: os.Getenv("AIOS_ROOT_DIR"), Input: bytes.NewReader(p.Bytes(input, 0)), Output: &out, Error: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	wrapper := mustParse(t, out.Bytes())
	result := mustParse(t, []byte(p.S(wrapper.Get("content").Items[0].Get("text"))))
	current := fixture.Plan(t, h, "status", j.Obj())
	peer.Assert(t, "P17-MCP-max-candidates", len(result.Get("proposal").Get("candidates").Items) == 1 && p.S(result.Get("proposal").Get("status")) == "proposed" && len(current.Get("tasks").Items[0].Get("contextRequirements").Items) == 0, result)
}
