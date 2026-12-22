package memo_test

import (
	"encoding/json"
	"strings"
	"testing"
)

type compactPreviewRow struct {
	EventID   string `json:"eventId"`
	Compacted string `json:"compacted"`
	CreatedID string `json:"createdEventId"`
	Applied   bool   `json:"applied"`
}

func compactRun(t *testing.T, h *harness, args ...string) map[string]any {
	t.Helper()
	res := h.mustRun(append([]string{"compact", "--json"}, args...)...)
	var payload map[string]any
	if err := json.Unmarshal([]byte(res.Out), &payload); err != nil {
		t.Fatalf("compact output not JSON: %q (%v)", res.Out, err)
	}
	return payload
}

func TestCompactDryRunApplyScopeAndRestoreDigest(t *testing.T) {
	h := setup(t)
	oldBody := "Legacy deployment fix for scripts/aios.mjs\n\nRun `go test ./...` and check ERROR E1234 with CLIENT_ORDER."
	old := h.mustRun("add", oldBody, "--date", "2020-01-01", "--scope", "project_shared", "--no-supersede-hint")
	oldID := strings.TrimPrefix(strings.Split(strings.TrimSpace(old.Out), "\n")[0], "Memo added: ")
	if !eventIDPattern.MatchString(oldID) {
		t.Fatalf("unexpected add output: %q", old.Out)
	}
	pinned := h.mustRun("add", "Pinned old rule scripts/keep.mjs", "--date", "2020-01-01", "--scope", "project_shared", "--tags", "pinned", "--no-supersede-hint")
	pinnedID := strings.TrimPrefix(strings.Split(strings.TrimSpace(pinned.Out), "\n")[0], "Memo added: ")
	h.mustRun("add", "handoff lineage scripts/handoff.mjs", "--date", "2020-01-01", "--scope", "project_shared", "--tags", "handoff", "--no-supersede-hint")
	h.mustRun("add", "Private hot note scripts/private.mjs", "--date", "2020-01-01", "--scope", "agent_private", "--agent", "agent-a", "--no-supersede-hint")

	// Dry run is the default and must not write.
	dry := compactRun(t, h, "--scope", "project_shared")
	if dry["applied"] != false {
		t.Fatalf("default compact must be dry run: %+v", dry)
	}
	beforeItems, _ := dry["items"].([]any)
	for _, raw := range beforeItems {
		item := raw.(map[string]any)
		if item["eventId"] == pinnedID {
			t.Fatalf("protected event must be excluded from compaction: %+v", raw)
		}
	}
	items := beforeItems
	found := false
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["eventId"] == oldID {
			found = true
			if item["applied"] != false {
				t.Fatalf("dry-run item marked applied: %+v", item)
			}
			if !strings.Contains(strings.ToLower(item["compacted"].(string)), "scripts/aios.mjs") {
				t.Fatalf("compacted view lost high-signal token: %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("cold original missing from compact preview: %+v", dry)
	}
	// Scope filter keeps agent_private out.
	for _, raw := range items {
		if strings.Contains(raw.(map[string]any)["compacted"].(string), "private.mjs") {
			t.Fatalf("scope filter leaked private memory: %+v", raw)
		}
	}
	applied := compactRun(t, h, "--scope", "project_shared", "--apply")
	rows, _ := applied["items"].([]any)
	createdID := ""
	for _, raw := range rows {
		item := raw.(map[string]any)
		if item["eventId"] == oldID && item["applied"] == true {
			createdID, _ = item["createdEventId"].(string)
		}
	}
	if createdID == "" {
		t.Fatalf("apply did not create compacted event: %+v", applied)
	}
	restored := h.mustRun("restore", oldID, "--json")
	var payload map[string]any
	if err := json.Unmarshal([]byte(restored.Out), &payload); err != nil {
		t.Fatalf("restore output not JSON: %q", restored.Out)
	}
	if payload["matchesOriginal"] != true || payload["restoredEventId"] != oldID || payload["sha256"] == "" {
		t.Fatalf("restore digest mismatch: %+v", payload)
	}
	if _, err := h.runTyped("restore", createdID); err != nil {
		t.Fatalf("restore via compaction id failed: %v", err)
	}
}

func memoAddID(t *testing.T, h *harness, args ...string) string {
	t.Helper()
	out := h.mustRun(append([]string{"add"}, args...)...)
	id := strings.TrimPrefix(strings.Split(strings.TrimSpace(out.Out), "\n")[0], "Memo added: ")
	if !eventIDPattern.MatchString(id) {
		t.Fatalf("unexpected add output: %q", out.Out)
	}
	return id
}

func compactItemIDs(t *testing.T, payload map[string]any) map[string]bool {
	t.Helper()
	ids := map[string]bool{}
	items, _ := payload["items"].([]any)
	for _, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			if id, _ := item["eventId"].(string); id != "" {
				ids[id] = true
			}
		}
	}
	return ids
}

func TestCompactSkipsSupersededAndDreamArchivedEvents(t *testing.T) {
	h := setup(t)
	oldBody := "Legacy deploy note for scripts/deploy.mjs with rollback checklist."
	oldID := memoAddID(t, h, oldBody, "--date", "2020-01-01", "--scope", "project_shared", "--no-supersede-hint")
	h.mustRun("add", "Current deploy note for scripts/deploy.mjs with rollback checklist.", "--date", "2026-12-20", "--scope", "project_shared", "--supersedes", oldID, "--no-supersede-hint")
	archivedID := memoAddID(t, h, "Archived deploy note for scripts/deploy.mjs with rollback checklist.", "--date", "2020-01-01", "--scope", "project_shared", "--no-supersede-hint")
	receipt, _ := json.Marshal(map[string]any{"kind": "memo.dream-governance-receipt", "proposalId": "archive-p1", "action": "archive", "decision": "ALLOW", "at": "2025-01-02T00:00:00Z"})
	proposal, _ := json.Marshal(map[string]any{"kind": "memo.dream-consolidation-proposal", "proposalId": "archive-p1", "actions": []map[string]any{{"eventId": archivedID}}})
	h.write(".aios/memo/dream/governance/events.jsonl", string(receipt)+"\n")
	h.write(".aios/memo/dream/proposals/archive-p1.json", string(proposal))

	ids := compactItemIDs(t, compactRun(t, h, "--scope", "project_shared"))
	if ids[oldID] {
		t.Fatalf("superseded event must be skipped: %+v", ids)
	}
	if ids[archivedID] {
		t.Fatalf("dream-archived event must be skipped: %+v", ids)
	}
}

func TestCompactRestoreDigestTrimsOriginalWhitespace(t *testing.T) {
	h := setup(t)
	body := "  Legacy deploy note for scripts/trim.mjs with rollback checklist.  \n"
	oldID := memoAddID(t, h, "--body", body, "--date", "2020-01-01", "--scope", "project_shared", "--no-supersede-hint")
	applied := compactRun(t, h, "--scope", "project_shared", "--apply")
	if !compactItemIDs(t, applied)[oldID] {
		t.Fatalf("whitespace-padded original was not compacted: %+v", applied)
	}
	restored := h.mustRun("restore", oldID, "--json")
	var payload map[string]any
	if err := json.Unmarshal([]byte(restored.Out), &payload); err != nil {
		t.Fatalf("restore output not JSON: %q", restored.Out)
	}
	if payload["matchesOriginal"] != true || payload["restoredEventId"] != oldID {
		t.Fatalf("restore digest rejected whitespace-padded original: %+v", payload)
	}
}

func (h *harness) runTyped(args ...string) (result, error) {
	r := h.run(args...)
	if r.Exit != 0 {
		return r, &memoTestError{r.Err}
	}
	return r, nil
}

type memoTestError struct{ msg string }

func (e *memoTestError) Error() string { return e.msg }
