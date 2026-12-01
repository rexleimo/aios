package store_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestAuthoredAuthorityMatchesPublicJavaScript(t *testing.T) {
	s := fixture(t)
	identities := []any{nil, map[string]any{"principalId": "p", "producerType": "agent", "agentId": " Agent-X ", "role": "invalid", "sourceHash": "sha256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "capabilities": []any{"memo:read", "memo:read", ""}}, map[string]any{"principalId": "p", "producerType": "human"}, map[string]any{"principalId": "p", "producerType": "tool", "capabilities": []string{"memo:publish-shared"}}, map[string]any{"principalId": "p", "producerType": "runtime", "capabilities": []string{"memo:promote-shared"}}, map[string]any{"producerType": "agent", "capabilities": []string{"memo:publish-shared"}}}
	for _, scope := range []string{"project_shared", "agent_private", "agent_ephemeral"} {
		for _, identity := range identities {
			opts := map[string]any{"storage": "file", "space": " Authority ", "text": " authority ", "scope": scope, "agent": "fallback", "runtimeIdentity": identity, "claimStatus": "verified", "validAt": "2024-01-02", "entities": []string{"one", "one", "two"}, "evidenceRef": "test:receipt"}
			got := mustAppend(t, s, opts)
			req := request(s, "append", "file")
			for k, v := range opts {
				req[k] = v
			}
			want := oracle(t, req).(map[string]any)
			for _, key := range []string{"eventId", "seq", "ts"} {
				delete(got, key)
				delete(want, key)
			}
			equalJSON(t, got, want)
		}
	}
}

func TestTemporalFoldMatchesJavaScript(t *testing.T) {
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
	for _, asOf := range []string{"2020-06-01", "2022-06-01", "2025-01-01"} {
		for _, invalid := range []bool{false, true} {
			equalJSON(t, store.FilterTemporal(events, asOf, invalid), oracle(t, map[string]any{"action": "temporal", "events": events, "asOf": asOf, "includeInvalid": invalid}))
		}
	}
	for _, event := range events {
		if event["invalidAt"] != nil {
			t.Fatal("fold mutated source")
		}
	}
}

func TestUnicodeLegacyFieldsAndLexicalPaths(t *testing.T) {
	s := fixture(t)
	raw := map[string]any{"text": "\ufeffmemo\ufeff", "space": "\ufeffİ / 测试\ufeff", "scope": "agent\u00a0private", "agent": "\ufeffİ\ufeff", "refs": []string{"#\ufeffref\ufeff", "\u0085"}, "ts": "2024-01-01", "entities": []string{"\ufeffentity\ufeff"}}
	data, _ := json.Marshal(raw)
	write(t, filepath.Join(s.MemoRoot, "file", "events.jsonl"), string(data)+"\n")
	rows, err := s.Collect(context.Background(), "file", "")
	if err != nil {
		t.Fatal(err)
	}
	req := request(s, "collect", "file")
	req["space"] = ""
	equalJSON(t, rows, oracle(t, req))
	for _, workspace := range []string{s.WorkspaceRoot, filepath.Join(s.WorkspaceRoot, " spaced "), " spaced ", " "} {
		env := map[string]string{"AIOS_PROJECT_STATE_DIR": " state ", "AIOS_NO_WORKSPACE_REGISTRY": "1"}
		opened, err := store.Open(store.Config{Workspace: workspace, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		req := map[string]any{"action": "paths", "workspaceRoot": workspace, "env": env}
		want := oracle(t, req)
		equalJSON(t, map[string]any{"workspaceRoot": opened.WorkspaceRoot, "stateRoot": opened.StateRoot, "memoRoot": opened.MemoRoot}, want)
	}
}

func TestTimestampNormalizationMatchesJavaScript(t *testing.T) {
	values := []string{"2024-02-30", "2024-01-02T03:04:05", "2024-01-02T24:00:00Z", "2024-01-02T03:04:05.123456Z", "2024-01-01T12:34Z", "2024-01-02 03:04:05", "Mon, 01 Jan 2024 00:00:00 GMT", "bad", "2024-13-01", "2024-02-32"}
	got := []string{}
	for _, v := range values {
		got = append(got, store.NormalizeISO(v))
	}
	equalJSON(t, got, oracle(t, map[string]any{"action": "dates", "values": values}))
}
