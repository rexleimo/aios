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

func legacyPlan(version int) j.Value {
	return p.Object(
		"schemaVersion", version,
		"title", "Legacy plan",
		"objective", "Preserve fields across schema upgrade",
		"workItemId", "legacy-item",
		"status", "active",
		"route", "implement",
		"retained", "keep-me",
		"tasks", j.Arr(p.Object("id", "t1", "title", "Task 1", "status", "pending", "targets", []string{"src/main.go"})),
		"evidence", j.Arr(),
	)
}

func TestPlanIOCompatibilityThroughNativeSDK(t *testing.T) {
	type ioCase struct {
		id       string
		raw      *j.Value
		state    *j.Value
		expected j.Value
	}
	corrupt := j.Str("{not-json")
	v1, v2, v3 := legacyPlan(1), legacyPlan(2), legacyPlan(3)
	openPlan := p.Object(
		"schemaVersion", 3,
		"title", "Open bookkeeping",
		"status", "active",
		"tasks", j.Arr(p.Object("id", "t1", "title", "Open task", "status", "pending")),
		"evidence", j.Arr(),
	)
	donePlan := p.Object(
		"schemaVersion", 3,
		"title", "Done bookkeeping",
		"status", "active",
		"tasks", j.Arr(p.Object("id", "t1", "title", "Done task", "status", "done")),
		"evidence", j.Arr(p.Object("kind", "note", "value", "Verified", "at", "2026-11-28T00:00:00.000Z")),
	)

	cases := []ioCase{
		{id: "IO-missing-read", expected: p.Of(nil)},
		{id: "IO-corrupt-read", raw: &corrupt, expected: p.Of(nil)},
		{id: "IO-directory-read", expected: p.Of(nil)},
		{id: "IO-v1-read", raw: &v1, expected: p.Object("schemaVersion", 3, "unchangedBytes", true)},
		{id: "IO-v2-read", raw: &v2, expected: p.Object("schemaVersion", 2, "unchangedBytes", true)},
		{id: "IO-v3-read", raw: &v3, expected: p.Object("schemaVersion", 3, "unchangedBytes", true)},
		{id: "IO-v1-write-upgrade", raw: &v1, expected: p.Object("schemaVersion", 3, "status", "approved", "targets", []string{"src/main.go"})},
		{id: "IO-v2-write-upgrade", raw: &v2, expected: p.Object("schemaVersion", 3, "status", "approved", "retained", "keep-me", "targets", []string{"src/main.go"})},
		{id: "IO-v3-write-upgrade", raw: &v3, expected: p.Object("schemaVersion", 3, "status", "approved", "retained", "keep-me", "targets", []string{"src/main.go"})},
		{id: "IO-keyed-reuse", expected: p.Object("created", false, "recovered", false, "sameDocument", true, "documents", 1)},
		{id: "IO-keyed-corrupt-rescaffold", expected: p.Object("created", false, "recovered", true, "sameDocument", true, "evidence", 0)},
		{id: "IO-second-mirror-failure-order", expected: p.Object("activeExists", true, "documents", 0, "keyedTargetRemainsDirectory", true)},
		{id: "IO-bookkeeping-not-authority", state: &openPlan, expected: p.Object("ok", false, "reasons", []string{"1 task(s) not done: t1", "no verification evidence attached (use plan add-evidence)"})},
		{id: "IO-bookkeeping-complete", state: &donePlan, expected: p.Object("ok", true, "reasons", []string{})},
		{id: "IO-force-done-source-compat", expected: p.Object("status", "done", "rexStateExists", false)},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			h, root := fixture.New(t)
			if tc.raw != nil {
				seed(t, root, *tc.raw)
			}
			var observed j.Value
			switch {
			case tc.id == "IO-missing-read" || tc.id == "IO-corrupt-read" || tc.id == "IO-directory-read":
				if tc.id == "IO-directory-read" {
					if err := os.MkdirAll(filepath.Join(root, ".aios", "planning", "active.json"), 0700); err != nil {
						t.Fatal(err)
					}
				}
				view := fixture.Plan(t, h, "status", j.Obj())
				observed = view.Get("active")
			case strings.HasSuffix(tc.id, "-read"):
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
			case strings.HasSuffix(tc.id, "-write-upgrade"):
				state := fixture.Plan(t, h, "set-status", p.Object("status", "approved"))
				observed = p.Object("schemaVersion", state.Get("schemaVersion"), "status", state.Get("status"), "targets", state.Get("tasks").Items[0].Get("targets"))
				if p.Has(state, "retained") {
					observed.Set("retained", state.Get("retained"))
				}
			case tc.id == "IO-keyed-reuse":
				first := fixture.Plan(t, h, "start", p.Object("title", "Initial wording", "workItem", "source-id"))
				again := fixture.Plan(t, h, "start", p.Object("title", "Changed wording", "workItem", "source-id"))
				documents, err := os.ReadDir(filepath.Join(root, "docs", "plans"))
				if err != nil {
					t.Fatal(err)
				}
				observed = p.Object("created", again.Get("ledger").Get("created"), "recovered", again.Get("ledger").Get("recovered"), "sameDocument", p.S(first.Get("relativePath")) == p.S(again.Get("relativePath")), "documents", len(documents))
			case tc.id == "IO-keyed-corrupt-rescaffold":
				first := fixture.Plan(t, h, "start", p.Object("title", "Source identity", "workItem", "source-id"))
				fixture.Plan(t, h, "add-evidence", p.Object("kind", "note", "value", "Real fixture bookkeeping"))
				if err := os.WriteFile(filepath.Join(root, ".aios", "planning", "plans", "source-id.json"), []byte("{broken"), 0600); err != nil {
					t.Fatal(err)
				}
				again := fixture.Plan(t, h, "start", p.Object("title", "Recovered identity", "workItem", "source-id"))
				observed = p.Object("created", again.Get("ledger").Get("created"), "recovered", again.Get("ledger").Get("recovered"), "sameDocument", p.S(first.Get("relativePath")) == p.S(again.Get("relativePath")), "evidence", len(p.List(again.Get("evidence"))))
			case tc.id == "IO-second-mirror-failure-order":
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
			case tc.id == "IO-bookkeeping-not-authority" || tc.id == "IO-bookkeeping-complete":
				seed(t, root, *tc.state)
				gate := fixture.Plan(t, h, "gate", j.Obj())
				observed = p.Object("ok", gate.Get("ok"), "reasons", gate.Get("reasons"))
			case tc.id == "IO-force-done-source-compat":
				fixture.Plan(t, h, "start", p.Object("title", "Bookkeeping"))
				state := fixture.Plan(t, h, "set-status", p.Object("status", "done", "force", true))
				_, rexErr := os.Stat(filepath.Join(root, ".rex-harness"))
				observed = p.Object("status", state.Get("status"), "rexStateExists", rexErr == nil)
			}
			if !p.Equal(observed, tc.expected) {
				t.Fatalf("native IO mismatch: got=%s want=%s", p.Bytes(observed, 0), p.Bytes(tc.expected, 0))
			}
		})
	}
}
