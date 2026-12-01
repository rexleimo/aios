package store_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestAuthoredAuthority(t *testing.T) {
	s := fixture(t)
	cases := []struct {
		name        string
		scope       string
		identity    any
		wantRole    string
		wantAgent   string
		wantStatus  string
		wantTrust   string
		wantProd    string
		wantSrcHash string
	}{
		{
			name: "manual-shared", scope: "project_shared", identity: nil,
			wantRole: "user", wantAgent: "fallback", wantStatus: "verified",
			wantTrust: "local_manual", wantProd: "manual",
		},
		{
			name:  "agent-shared-without-publish-cap",
			scope: "project_shared",
			identity: map[string]any{
				"principalId": "p", "producerType": "agent", "agentId": " Agent-X ",
				"role": "invalid", "sourceHash": "sha256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
				"capabilities": []any{"memo:read", "memo:read", ""},
			},
			wantRole: "assistant", wantAgent: "agent-x", wantStatus: "candidate",
			wantTrust: "runtime_attested", wantProd: "agent",
			wantSrcHash: strings.Repeat("a", 64),
		},
		{
			name:  "agent-private-verified",
			scope: "agent_private",
			identity: map[string]any{
				"principalId": "p", "producerType": "agent", "agentId": " Agent-X ",
			},
			wantRole: "assistant", wantAgent: "agent-x", wantStatus: "verified",
			wantTrust: "runtime_attested", wantProd: "agent",
		},
		{
			name: "human-shared-verified", scope: "project_shared",
			identity: map[string]any{"principalId": "p", "producerType": "human"},
			wantRole: "user", wantAgent: "fallback", wantStatus: "verified",
			wantTrust: "runtime_attested", wantProd: "human",
		},
		{
			name: "tool-publish-shared-verified", scope: "project_shared",
			identity: map[string]any{"principalId": "p", "producerType": "tool", "capabilities": []string{"memo:publish-shared"}},
			wantRole: "tool", wantAgent: "fallback", wantStatus: "verified",
			wantTrust: "runtime_attested", wantProd: "tool",
		},
		{
			name: "runtime-promote-shared-verified", scope: "project_shared",
			identity: map[string]any{"principalId": "p", "producerType": "runtime", "capabilities": []string{"memo:promote-shared"}},
			wantRole: "user", wantAgent: "fallback", wantStatus: "verified",
			wantTrust: "runtime_attested", wantProd: "runtime",
		},
		{
			name: "missing-principal-falls-back-to-manual", scope: "agent_ephemeral",
			identity: map[string]any{"producerType": "agent", "capabilities": []string{"memo:publish-shared"}},
			wantRole: "user", wantAgent: "fallback", wantStatus: "verified",
			wantTrust: "local_manual", wantProd: "manual",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mustAppend(t, s, map[string]any{
				"storage": "file", "space": " Authority ", "text": " authority ",
				"scope": tc.scope, "agent": "fallback", "runtimeIdentity": tc.identity,
				"claimStatus": "verified", "validAt": "2024-01-02",
				"entities": []string{"one", "one", "two"}, "evidenceRef": "test:receipt",
			})
			if got["role"] != tc.wantRole || got["agent"] != tc.wantAgent || got["claimStatus"] != tc.wantStatus {
				t.Fatalf("authority mismatch: got role=%v agent=%v status=%v", got["role"], got["agent"], got["claimStatus"])
			}
			if got["space"] != "Authority" || got["spaceKey"] != "authority" || got["validAt"] != "2024-01-02T00:00:00.000Z" {
				t.Fatalf("normalized fields mismatch: %#v", got)
			}
			prov := got["provenance"].(store.Event)
			if prov["trust"] != tc.wantTrust || prov["producerType"] != tc.wantProd || prov["sourceHash"] != tc.wantSrcHash {
				t.Fatalf("provenance mismatch: %#v", prov)
			}
			equalJSON(t, got["entities"], []string{"one", "two"})
		})
	}
}

func TestTemporalFold(t *testing.T) {
	events := []store.Event{
		{"eventId": "a", "spaceKey": "default", "scope": "project_shared", "text": "old", "ts": "2020-01-01", "validAt": "2020-01-01", "claimStatus": "verified"},
		{"eventId": "private", "spaceKey": "default", "scope": "agent_private", "agent": "owner", "text": "private", "ts": "2020-01-01", "claimStatus": "verified"},
		{"eventId": "cross-space", "spaceKey": "elsewhere", "scope": "project_shared", "text": "foreign", "ts": "2020-01-01"},
		{"eventId": "candidate", "spaceKey": "default", "scope": "project_shared", "claimStatus": "candidate", "validAt": "2021-01-01", "supersedes": []string{"a"}},
		{"eventId": "later", "spaceKey": "default", "scope": "project_shared", "claimStatus": "verified", "validAt": "2023-01-01", "supersedes": []string{"a", "private", "cross-space", "missing"}},
		{"eventId": "earlier", "spaceKey": "default", "scope": "project_shared", "claimStatus": "verified", "validAt": "2022-01-01", "supersedes": []string{"a"}},
		{"eventId": "intruder", "spaceKey": "default", "scope": "agent_private", "agent": "intruder", "claimStatus": "verified", "validAt": "2021-01-01", "supersedes": []string{"private"}},
		{"eventId": "promoted", "spaceKey": "default", "scope": "project_shared", "claimStatus": "verified", "promotionOf": "draft", "validAt": "2024-01-01", "supersedes": []string{"private"}},
	}

	// Fold with includeInvalid=true verifies earliest superseding timestamp wins and authorization rules hold.
	all := store.FilterTemporal(events, "2025-01-01", true)
	byID := map[string]store.Event{}
	for _, row := range all {
		byID[eventID(row)] = row
	}
	if byID["a"]["invalidAt"] != "2022-01-01T00:00:00.000Z" || byID["a"]["supersededBy"] != "earlier" {
		t.Fatalf("event a should be superseded by earlier (2022), got %#v", byID["a"])
	}
	if byID["private"]["invalidAt"] != "2024-01-01T00:00:00.000Z" || byID["private"]["supersededBy"] != "promoted" {
		t.Fatalf("event private should be superseded by promoted (2024), got %#v", byID["private"])
	}
	if byID["cross-space"]["invalidAt"] != nil {
		t.Fatalf("cross-space must not be superseded: %#v", byID["cross-space"])
	}

	// Point-in-time visibility checks.
	vis2020 := idsOf(store.FilterTemporal(events, "2020-06-01", false))
	equalJSON(t, vis2020, []string{"a", "private", "cross-space"})

	vis2022 := idsOf(store.FilterTemporal(events, "2022-06-01", false))
	equalJSON(t, vis2022, []string{"private", "cross-space", "candidate", "earlier", "intruder"})

	vis2025 := idsOf(store.FilterTemporal(events, "2025-01-01", false))
	equalJSON(t, vis2025, []string{"cross-space", "candidate", "later", "earlier", "intruder", "promoted"})

	for _, event := range events {
		if event["invalidAt"] != nil {
			t.Fatal("fold mutated source")
		}
	}
}

func idsOf(rows []store.Event) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = eventID(row)
	}
	return out
}

func TestUnicodeLegacyFieldsAndLexicalPaths(t *testing.T) {
	s := fixture(t)
	raw := map[string]any{
		"text": "\ufeffmemo\ufeff", "space": "\ufeffİ / 测试\ufeff",
		"scope": "agent\u00a0private", "agent": "\ufeffİ\ufeff",
		"refs": []string{"#\ufeffref\ufeff", "\u0085"}, "ts": "2024-01-01",
		"entities": []string{"\ufeffentity\ufeff"},
	}
	data, _ := json.Marshal(raw)
	write(t, filepath.Join(s.MemoRoot, "file", "events.jsonl"), string(data)+"\n")
	rows, err := s.Collect(context.Background(), "file", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	row := rows[0]
	if row["space"] != "İ / 测试" || row["scope"] != "agent_private" || row["validAt"] != "2024-01-01T00:00:00.000Z" {
		t.Fatalf("unexpected unicode normalization: %#v", row)
	}
	equalJSON(t, row["refs"], []string{"ref", "\u0085"})
	equalJSON(t, row["entities"], []string{"entity"})

	for _, workspace := range []string{s.WorkspaceRoot, filepath.Join(s.WorkspaceRoot, " spaced ")} {
		env := map[string]string{"AIOS_PROJECT_STATE_DIR": " state ", "AIOS_NO_WORKSPACE_REGISTRY": "1"}
		opened, err := store.Open(store.Config{Workspace: workspace, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		wantState := filepath.Join(opened.WorkspaceRoot, "state")
		wantMemo := filepath.Join(wantState, "memo")
		if opened.StateRoot != wantState || opened.MemoRoot != wantMemo {
			t.Fatalf("paths mismatch: state=%q memo=%q want %q / %q", opened.StateRoot, opened.MemoRoot, wantState, wantMemo)
		}
	}
}

func TestTimestampNormalization(t *testing.T) {
	t.Setenv("TZ", "UTC")
	cases := []struct {
		raw  string
		want string
	}{
		{"2024-02-30", ""},
		{"2024-01-02T03:04:05", "2024-01-02T03:04:05.000Z"},
		{"2024-01-02T24:00:00Z", ""},
		{"2024-01-02T03:04:05.123456Z", "2024-01-02T03:04:05.123Z"},
		{"2024-01-01T12:34Z", "2024-01-01T12:34:00.000Z"},
		{"2024-01-02 03:04:05", "2024-01-02T03:04:05.000Z"},
		{"Mon, 01 Jan 2024 00:00:00 GMT", "2024-01-01T00:00:00.000Z"},
		{"bad", ""},
		{"2024-13-01", ""},
		{"2024-02-32", ""},
	}
	for _, tc := range cases {
		if got := store.NormalizeISO(tc.raw); got != tc.want {
			t.Errorf("NormalizeISO(%q) = %q; want %q", tc.raw, got, tc.want)
		}
	}
}
