package authority_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestPublicHookInjectAndStatuslineContracts(t *testing.T) {
	_, peer := fixture.Observed(t)
	sourceRoot := peer.RepoRoot
	payload := p.Object("prompt", "Inspect explicit status", "explicitIntent", "read-only", "cwd", peer.Root, "session_id", "hook-observation")
	var out, stderr bytes.Buffer
	err := cli.Run(context.Background(), []string{"hook-user-prompt", "--client", "OpenCode"}, cli.Config{
		WorkspaceRoot:    peer.Root,
		InstallationRoot: sourceRoot,
		Input:            bytes.NewReader(p.Bytes(payload, 0)),
		Output:           &out,
		Error:            &stderr,
	})
	if err != nil {
		t.Fatal(stderr.String())
	}
	native := mustParse(t, out.Bytes())
	_, planErr := os.Stat(filepath.Join(peer.Root, ".aios", "planning", "active.json"))
	peer.Assert(t, "P14-public-hook-direct-contract", native.Kind == j.Object && os.IsNotExist(planErr), native)

	out.Reset()
	stderr.Reset()
	err = cli.Run(context.Background(), []string{"inject", "--task", "/single Inspect explicit status", "--client", "opencode"}, cli.Config{
		WorkspaceRoot:    peer.Root,
		InstallationRoot: sourceRoot,
		Input:            bytes.NewReader(nil),
		Output:           &out,
		Error:            &stderr,
	})
	if err != nil {
		t.Fatal(stderr.String())
	}
	injectText := out.String()
	peer.Assert(t, "public-inject-direct-contract", strings.Contains(injectText, "direct") || strings.TrimSpace(injectText) == "", p.Object("inject", injectText))

	out.Reset()
	stderr.Reset()
	err = cli.Run(context.Background(), []string{"statusline"}, cli.Config{
		WorkspaceRoot:    peer.Root,
		InstallationRoot: sourceRoot,
		Input:            bytes.NewReader(nil),
		Output:           &out,
		Error:            &stderr,
	})
	if err != nil {
		t.Fatal(stderr.String())
	}
	peer.Assert(t, "public-statusline-empty-contract", strings.Contains(out.String(), "no active plan"), p.Object("statusline", out.String()))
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
	err := cli.RunMCP(context.Background(), cli.Config{
		WorkspaceRoot:    peer.Root,
		InstallationRoot: peer.RepoRoot,
		Input:            bytes.NewReader(p.Bytes(input, 0)),
		Output:           &out,
		Error:            &stderr,
	})
	if err != nil {
		t.Fatal(err)
	}
	wrapper := mustParse(t, out.Bytes())
	result := mustParse(t, []byte(p.S(wrapper.Get("content").Items[0].Get("text"))))
	current := fixture.Plan(t, h, "status", j.Obj())
	peer.Assert(t, "P17-MCP-max-candidates", len(result.Get("proposal").Get("candidates").Items) == 1 && p.S(result.Get("proposal").Get("status")) == "proposed" && len(current.Get("tasks").Items[0].Get("contextRequirements").Items) == 0, result)
}
