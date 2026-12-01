package authority_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func planCLI(t *testing.T, root string, args ...string) (j.Value, error, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	err := cli.Run(context.Background(), args, cli.Config{WorkspaceRoot: root, InstallationRoot: os.Getenv("AIOS_ROOT_DIR"), Input: bytes.NewReader(nil), Output: &out, Error: &stderr})
	value, _ := j.Parse(out.Bytes())
	return value, err, stderr.String()
}
func TestDeclaredCLIFlagsProduceObservableNativeBehavior(t *testing.T) {
	t.Run("identity-title-objective-task-client-session-source-workspace-json", func(t *testing.T) {
		_, peer := fixture.Observed(t)
		value, err, diagnostic := planCLI(t, peer.Root, "start", "--title", "Flag ledger", "--objective", "Public objective", "--task", "Public task", "--client", "opencode", "--session", "flag-session", "--source", "owned-flags", "--work-item", "flag-ledger", "--workspace", peer.Root, "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		peer.Assert(t, "flags-start", p.S(value.Get("title")) == "Flag ledger" && p.S(value.Get("objective")) == "Public objective" && p.S(value.Get("client")) == "opencode" && p.S(value.Get("sessionId")) == "flag-session" && p.S(value.Get("source")) == "owned-flags" && p.S(value.Get("workItemId")) == "flag-ledger", value)
		id := p.S(value.Get("tasks").Items[0].Get("id"))
		if err = os.WriteFile(filepath.Join(peer.Root, "target.go"), []byte("package fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
		task, err, diagnostic := planCLI(t, peer.Root, "task", "--task-id", id, "--title", "Declared task", "--acceptance", "Exit observed", "--context", "target.go:Read actual target", "--target", "target.go", "--allow-write", "target.go", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		found := task.Get("state").Get("tasks").Items[0]
		peer.Assert(t, "flags-task-declarations", p.S(found.Get("title")) == "Declared task" && p.S(found.Get("acceptance")) == "Exit observed" && len(found.Get("contextRequirements").Items) == 1 && len(found.Get("targets").Items) == 1 && len(found.Get("allowedWrites").Items) == 1, found)
		_, err, diagnostic = planCLI(t, peer.Root, "task", id, "--propose-context", "--target", "target.go", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		confirmation, err, diagnostic := planCLI(t, peer.Root, "task", id, "--confirm-context-candidates", "--candidate-ref", "target.go", "--confirmed-by", "owned-test-operator", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		peer.Assert(t, "flags-explicit-context-confirmation", p.S(confirmation.Get("proposal").Get("status")) == "confirmed", confirmation)
		note, err, diagnostic := planCLI(t, peer.Root, "add-evidence", "--kind", "note", "--value", "Owned observable note", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		peer.Assert(t, "flags-evidence-note", len(note.Get("evidence").Items) > 0, note.Get("evidence"))
		done, err, diagnostic := planCLI(t, peer.Root, "set-status", "--status", "done", "--note", "Bookkeeping only", "--force", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		peer.Assert(t, "flags-status-note-force", p.S(done.Get("status")) == "done", done)
		_, err, diagnostic = planCLI(t, peer.Root, "show", "--html", "--format", "both", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		html, readErr := os.ReadFile(filepath.Join(peer.Root, ".aios", "planning", "review.html"))
		peer.Assert(t, "flags-html-format", readErr == nil && bytes.Contains(html, []byte("Flag ledger")), p.Object("pageWritten", readErr == nil))
	})
	t.Run("message-intent-policy-dry-run-new-work-item", func(t *testing.T) {
		_, peer := fixture.Observed(t)
		view, err, diagnostic := planCLI(t, peer.Root, "auto-gate", "--message", "Observe declared flags", "--explicit-intent", "grill", "--policy-mode", "strict", "--dry-run", "--new-work-item", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		_, planErr := os.Stat(filepath.Join(peer.Root, ".aios", "planning", "active.json"))
		peer.Assert(t, "flags-explicit-dry-run", view.Get("dryRun").Truthy() && p.S(view.Get("policy").Get("mode")) == "strict" && os.IsNotExist(planErr), view)
	})
	t.Run("activation-token-evidence-and-artifact-files", func(t *testing.T) {
		h, peer := fixture.Observed(t)
		command := fixture.BeginSkill(t, h)
		before := fixture.Authority(t, peer.Root, command)
		file := filepath.Join(peer.Root, "invalid-artifact.json")
		if err := os.WriteFile(file, []byte("[]"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, flag := range []string{"--testability-file", "--requirements-file", "--wayfinder-file", "--planning-file"} {
			t.Run(flag, func(t *testing.T) {
				_, err, diagnostic := planCLI(t, peer.Root, "capability-evidence", "--activation", p.S(command.Get("activationId")), "--command-token", p.S(command.Get("executionToken")), "--evidence-kind", "acceptance-criteria-recorded", "--evidence-ref", "artifact:owned-flags", flag, file, "--json")
				peer.Assert(t, "flags-artifact-"+flag, err != nil && diagnostic != "" && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("flag", flag, "rejected", err != nil))
			})
		}
		result, err, diagnostic := planCLI(t, peer.Root, "capability-evidence", "--activation", p.S(command.Get("activationId")), "--command-token", p.S(command.Get("executionToken")), "--evidence-kind", "acceptance-criteria-recorded", "--evidence-ref", "artifact:owned-flags", "--json")
		if err != nil {
			t.Fatal(diagnostic)
		}
		peer.Assert(t, "flags-real-manual-evidence", p.S(result.Get("outcome")) == "blocked" && !bytes.Equal(before, fixture.Authority(t, peer.Root, command)), result)
	})
}
