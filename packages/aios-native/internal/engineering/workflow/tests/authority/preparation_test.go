package authority_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	providers "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/providers"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// Synthetic read-side inputs copied from the accepted source test seam. They do
// not attest a live run, promote an installed Agent, or fabricate Rex authority.
func promotionFixture(t *testing.T, root, id string) {
	t.Helper()
	execution := p.Object("runner", "aios.harness.one-shot.v1", "receiptId", "test-receipt", "clientId", "test-client", "agentId", id, "sessionId", "test-session", "invocation", p.Object("command", "test-client", "argsSha256", p.Hash([]byte("[]")), "cwd", root), "exitCode", 0, "stdoutSha256", p.Hash([]byte("test output")), "stderrSha256", p.Hash(nil), "observedAt", "2026-07-19T00:00:00.000Z")
	smoke := p.Object("schemaVersion", 2, "kind", "aios.agent-live-smoke.v2", "status", "pass", "clientId", "test-client", "agentId", id, "sessionId", "test-session", "execution", execution, "metrics", p.Object("sessionId", "test-session", "preSendRefId", "test-pre-send", "postReceiveRefId", "test-post-receive"))
	provenance := p.Object("schemaVersion", 2, "kind", "aios.live-execution-provenance.v2", "status", "verified", "clientId", "test-client", "agentId", id, "sessionId", "test-session", "receiptId", "test-receipt")
	for _, item := range []struct {
		file  string
		value j.Value
	}{{filepath.Join("agents", "smoke", id+".json"), smoke}, {filepath.Join("agents", "provenance", id+".json"), provenance}} {
		target := filepath.Join(root, ".aios", item.file)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, p.Bytes(item.value, 2), 0600); err != nil {
			t.Fatal(err)
		}
	}
	metrics := []byte{}
	for _, event := range []string{"pre_send", "post_receive"} {
		ref := "test-pre-send"
		if event == "post_receive" {
			ref = "test-post-receive"
		}
		row := p.Object("session_id", "test-session", "client_id", "test-client", "agent_id", id, "event_kind", event, "ref_id", ref, "saved_bytes", 1, "refs_count", 1)
		metrics = append(metrics, append(p.Bytes(row, 0), '\n')...)
	}
	target := filepath.Join(root, ".aios", "interception", "metrics", "agent-provider.jsonl")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, metrics, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestPrepareAgentCommandMatchesSourceFixtureAndRejectsTampering(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := providers.BeginAgent(t, h)
	sourceRoot := os.Getenv("AIOS_ROOT_DIR")
	id := p.S(command.Get("provider").Get("id"))
	promotionFixture(t, peer.Root, id)
	input := workflow.AgentPreparationRequest{Command: p.Bytes(command, 0), WorkflowDirective: "## AIOS WORKFLOW", UserRequest: "Inspect the owned fixture", SourceRoot: sourceRoot, EvidenceRoot: peer.Root}
	prepared, err := h.PrepareAgentCommand(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	moduleURL := (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(fixture.OracleSourceRoot(), "scripts/lib/execution/workflows/adapters/rex-agent-provider.mjs"))}).String()
	commandPath := filepath.Join(peer.Root, "command.json")
	if err = os.WriteFile(commandPath, input.Command, 0600); err != nil {
		t.Fatal(err)
	}
	script := "import fs from 'node:fs';import {prepareAiosAgentProviderExecution} from " + string(p.Bytes(j.Str(moduleURL), 0)) + ";\nconsole.log(JSON.stringify(await prepareAiosAgentProviderExecution({command:JSON.parse(fs.readFileSync(process.argv[2])),aiosRoot:process.argv[3],evidenceRoot:process.argv[4],workflowDirective:'## AIOS WORKFLOW',userRequest:'Inspect the owned fixture'})));\n"
	source := peer.Oracle(t, "preparation-oracle", script, commandPath, sourceRoot, peer.Root)
	native := p.Object("command", mustParse(t, prepared.Command), "agent", mustParse(t, prepared.Agent), "roleCard", string(prepared.RoleCard), "prompt", string(prepared.Prompt))
	peer.Assert(t, "positive-preparation-source-fixture", p.Equal(native, source), p.Object("native", native, "source", source, "syntheticPromotionInputs", true, "livePromotionClaim", false))
	target := filepath.Join(peer.Root, ".aios", "agents", "provenance", id+".json")
	if err = os.WriteFile(target, []byte(`{"schemaVersion":2,"kind":"aios.live-execution-provenance.v2","status":"verified","receiptId":"wrong-receipt"}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = h.PrepareAgentCommand(context.Background(), input)
	peer.Assert(t, "tampered-promotion-input-refused", err != nil && strings.Contains(err.Error(), "not workflow-enabled"), p.Object("rejected", err != nil))
}
func mustParse(t *testing.T, raw []byte) j.Value {
	t.Helper()
	value, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
