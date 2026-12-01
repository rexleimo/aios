package planio_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestMain(m *testing.M) { fixture.Main(m) }
func seed(t *testing.T, root string, raw j.Value) {
	t.Helper()
	target := filepath.Join(root, ".aios", "planning", "active.json")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	data := p.Bytes(raw, 2)
	if raw.Kind == j.String {
		data = []byte(raw.Text)
	}
	if err := os.WriteFile(target, data, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestFrozenPlanIOObservationsThroughNativeSDK(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("AIOS_WORKFLOW_IO_VECTORS"))
	if err != nil {
		t.Fatal(err)
	}
	source, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	rows := source.Get("records").Items
	if len(rows) != 15 {
		t.Fatalf("frozen IO count=%d", len(rows))
	}
	for _, row := range rows {
		t.Run(p.S(row.Get("id")), func(t *testing.T) {
			h, root := fixture.New(t)
			id := p.S(row.Get("id"))
			input := row.Get("input")
			if p.Has(input, "raw") {
				seed(t, root, input.Get("raw"))
			}
			var observed j.Value
			switch {
			case id == "IO-missing-read" || id == "IO-corrupt-read" || id == "IO-directory-read":
				if id == "IO-directory-read" {
					if err := os.MkdirAll(filepath.Join(root, ".aios", "planning", "active.json"), 0700); err != nil {
						t.Fatal(err)
					}
				}
				view := fixture.Plan(t, h, "status", j.Obj())
				observed = view.Get("active")
			case strings.HasSuffix(id, "-read"):
				file := filepath.Join(root, ".aios", "planning", "active.json")
				before, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				state := fixture.Plan(t, h, "status", j.Obj())
				after, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				observed = p.Object("schemaVersion", state.Get("schemaVersion"), "unchangedBytes", bytes.Equal(before, after))
			case strings.HasSuffix(id, "-write-upgrade"):
				state := fixture.Plan(t, h, "set-status", p.Object("status", "approved"))
				observed = p.Object("schemaVersion", state.Get("schemaVersion"), "status", state.Get("status"), "retained", state.Get("retained"), "targets", state.Get("tasks").Items[0].Get("targets"))
			case id == "IO-keyed-reuse":
				first := fixture.Plan(t, h, "start", p.Object("title", "Initial wording", "workItem", "source-id"))
				again := fixture.Plan(t, h, "start", p.Object("title", "Changed wording", "workItem", "source-id"))
				documents, err := os.ReadDir(filepath.Join(root, "docs", "plans"))
				if err != nil {
					t.Fatal(err)
				}
				observed = p.Object("created", again.Get("ledger").Get("created"), "recovered", again.Get("ledger").Get("recovered"), "sameDocument", p.S(first.Get("relativePath")) == p.S(again.Get("relativePath")), "documents", len(documents))
			case id == "IO-keyed-corrupt-rescaffold":
				first := fixture.Plan(t, h, "start", p.Object("title", "Source identity", "workItem", "source-id"))
				fixture.Plan(t, h, "add-evidence", p.Object("kind", "note", "value", "Real fixture bookkeeping"))
				if err := os.WriteFile(filepath.Join(root, ".aios", "planning", "plans", "source-id.json"), []byte("{broken"), 0600); err != nil {
					t.Fatal(err)
				}
				again := fixture.Plan(t, h, "start", p.Object("title", "Recovered identity", "workItem", "source-id"))
				observed = p.Object("created", again.Get("ledger").Get("created"), "recovered", again.Get("ledger").Get("recovered"), "sameDocument", p.S(first.Get("relativePath")) == p.S(again.Get("relativePath")), "evidence", len(p.List(again.Get("evidence"))))
			case id == "IO-second-mirror-failure-order":
				target := filepath.Join(root, ".aios", "planning", "plans", "mirror.json")
				if err := os.MkdirAll(target, 0700); err != nil {
					t.Fatal(err)
				}
				_, err := h.Plan(context.Background(), workflow.PlanOperation{Kind: "start", Parameters: p.Bytes(p.Object("title", "Obstructed mirror", "workItem", "mirror"), 0)})
				if err == nil {
					t.Fatal("real mirror obstruction succeeded")
				}
				_, activeErr := os.Stat(filepath.Join(root, ".aios", "planning", "active.json"))
				documents, err := os.ReadDir(filepath.Join(root, "docs", "plans"))
				if err != nil {
					t.Fatal(err)
				}
				stat, err := os.Stat(target)
				if err != nil {
					t.Fatal(err)
				}
				observed = p.Object("activeExists", activeErr == nil, "documents", len(documents), "keyedTargetRemainsDirectory", stat.IsDir())
			case id == "IO-bookkeeping-not-authority":
				seed(t, root, input.Get("state"))
				gate := fixture.Plan(t, h, "gate", j.Obj())
				observed = p.Object("ok", gate.Get("ok"), "reasons", gate.Get("reasons"))
			case id == "IO-force-done-source-compat":
				fixture.Plan(t, h, "start", p.Object("title", "Bookkeeping"))
				state := fixture.Plan(t, h, "set-status", p.Object("status", "done", "force", true))
				_, rexErr := os.Stat(filepath.Join(root, ".rex-harness"))
				observed = p.Object("status", state.Get("status"), "rexStateExists", rexErr == nil)
			default:
				t.Fatalf("unimplemented frozen IO observation: %s", id)
			}
			if !p.Equal(observed, row.Get("expected")) {
				t.Fatalf("native source IO mismatch: got=%s want=%s", p.Bytes(observed, 0), p.Bytes(row.Get("expected"), 0))
			}
		})
	}
}
