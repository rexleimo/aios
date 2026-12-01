package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestCrossBackendReadWrite(t *testing.T) {
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			first := mustAppend(t, s, map[string]any{
				"storage": backend, "text": " Go writes 中文 😀 ",
				"entities": []any{" Go ", "Go", "中文"}, "evidenceRef": "test:receipt",
				"refs": []any{"##abc", "abc", " #later"}, "validAt": "2024-01-02",
				"turn": map[string]any{"id": "turn"},
			})
			rows, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || eventID(rows[0]) != eventID(first) {
				t.Fatalf("first event missing: %#v", rows)
			}
			equalJSON(t, rows[0]["entities"], []string{"Go", "中文"})
			equalJSON(t, rows[0]["refs"], []string{"abc", "later"})
			if rows[0]["text"] != "Go writes 中文 😀" || rows[0]["validAt"] != "2024-01-02T00:00:00.000Z" {
				t.Fatalf("unexpected row fields: %#v", rows[0])
			}

			second := mustAppend(t, s, map[string]any{
				"storage": backend, "text": "Go writes private 😀", "scope": "private",
				"agent": "Agent-A", "entities": []string{"go"}, "confidence": "high",
				"evidenceRef": "command:test", "refs": []string{"#abc"},
			})
			rows, err = s.Collect(context.Background(), backend, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 2 || eventID(rows[1]) != eventID(second) {
				t.Fatalf("expected 2 rows, got %#v", rows)
			}
			if rows[1]["scope"] != "agent_private" || rows[1]["agent"] != "agent-a" || rows[1]["confidence"] != "high" {
				t.Fatalf("unexpected second row: %#v", rows[1])
			}
			if backend == "split" {
				if _, err = os.Stat(filepath.Join(s.MemoRoot, "split", "events", "default", "000000000002.json")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestLegacyNormalization(t *testing.T) {
	s := fixture(t)
	rows := []any{
		map[string]any{
			"text": " legacy ", "spaceName": " Some / Space ", "memoryScope": "private",
			"agentNamespace": " Agent-X ", "seq": 3, "refs": []any{"##a", "a", false, 42},
			"entities":   []any{" A ", "A", false, map[string]any{"k": "v"}},
			"confidence": " HIGH ", "evidence_ref": " fixture:evidence ",
			"ts": "2024-01-01T12:00:00+02:00", "supersedes": []any{" a ", "a", ""},
			"supersedeDenied": []any{map[string]any{"eventId": "bad"}},
		},
		map[string]any{
			"text":        "legacy second",
			"provenance":  map[string]any{"trust": "runtime_attested", "producerType": "agent", "agentId": "AGENT"},
			"evidenceRef": []any{"must", "drop"},
		},
		map[string]any{"kind": "other", "text": "not memo"},
		false,
		nil,
	}
	var b strings.Builder
	for _, row := range rows {
		raw, _ := json.Marshal(row)
		b.Write(raw)
		b.WriteByte('\n')
	}
	write(t, filepath.Join(s.MemoRoot, "file", "events.jsonl"), b.String())
	got, err := s.Collect(context.Background(), "file", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 memo rows (filtering non-memo/primitives), got %d: %#v", len(got), got)
	}
	first := got[0]
	if first["space"] != "Some / Space" || first["spaceKey"] != "some-space" || first["scope"] != "agent_private" || first["agent"] != "agent-x" || first["validAt"] != "2024-01-01T10:00:00.000Z" {
		t.Fatalf("first legacy row mismatch: %#v", first)
	}
	equalJSON(t, first["refs"], []string{"a", "42"})
	equalJSON(t, first["supersedes"], []string{"a"})
	if first["confidence"] != "high" || first["evidenceRef"] != "fixture:evidence" {
		t.Fatalf("first legacy extraction mismatch: %#v", first)
	}
	second := got[1]
	if second["claimStatus"] != "candidate" {
		t.Fatalf("runtime_attested agent legacy row should default to candidate, got %#v", second["claimStatus"])
	}
	if _, hasRef := second["evidenceRef"]; hasRef {
		t.Fatalf("invalid array evidenceRef should be dropped: %#v", second["evidenceRef"])
	}
}

func TestMalformedJSONLPreventsAppendAndPreservesBytes(t *testing.T) {
	s := fixture(t)
	file := filepath.Join(s.MemoRoot, "file", "events.jsonl")
	before := "{\"text\":\"kept\",\"seq\":4}\n{broken\n"
	write(t, file, before)
	_, err := s.Append(context.Background(), map[string]any{"text": "must not land"})
	var coded *store.Error
	if !errors.As(err, &coded) || coded.Code != "AIOS_MEMO_STORAGE_JSONL_PARSE" || coded.Line != 2 {
		t.Fatalf("wrong parse error: %#v", err)
	}
	after, _ := os.ReadFile(file)
	if string(after) != before {
		t.Fatal("malformed stream altered")
	}
	if _, err = os.Stat(filepath.Join(s.MemoRoot, ".locks", "canonical-events.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("owned lock not released", err)
	}
}

func TestAuthorityAndTemporalDenials(t *testing.T) {
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			shared := mustAppend(t, s, map[string]any{"storage": backend, "text": "shared manual", "claimStatus": "candidate", "role": "assistant", "provenance": map[string]any{"trust": "runtime_attested"}})
			if shared["claimStatus"] != "verified" || shared["role"] != "user" {
				t.Fatal(shared)
			}
			private := mustAppend(t, s, map[string]any{"storage": backend, "text": "private owner", "scope": "private", "agent": "owner"})
			identity := map[string]any{"principalId": "runtime:1", "producerType": "agent", "agentId": "intruder", "capabilities": []string{}}
			candidate := mustAppend(t, s, map[string]any{"storage": backend, "text": "candidate forged verified", "runtimeIdentity": identity, "claimStatus": "verified", "supersedes": []string{eventID(shared), eventID(private), "absent"}, "validAt": "2024-02-01"})
			if candidate["claimStatus"] != "candidate" {
				t.Fatal(candidate)
			}
			equalJSON(t, candidate["supersedes"], []string{eventID(shared)})
			equalJSON(t, candidate["supersedeDenied"], []store.Event{{"eventId": eventID(private), "reason": "scope_or_principal_mismatch"}, {"eventId": "absent", "reason": "unknown_target"}})
			denied := mustAppend(t, s, map[string]any{"storage": backend, "text": "other private", "scope": "private", "agent": "intruder", "supersedes": []string{eventID(private)}})
			if _, ok := denied["supersedes"]; ok {
				t.Fatal("foreign private superseded")
			}
			rows, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 4 {
				t.Fatalf("expected 4 rows, got %d", len(rows))
			}
			folded := store.FilterTemporal(rows, "", true)
			for _, e := range folded {
				if eventID(e) == eventID(shared) && e["invalidAt"] != nil {
					t.Fatal("candidate retired shared fact")
				}
			}
		})
	}
}

func TestExtractionValidationDoesNotWrite(t *testing.T) {
	s := fixture(t)
	for _, fields := range []map[string]any{{"confidence": "low"}, {"evidenceRef": []string{"one", "two"}}} {
		fields["text"] = "bad extraction"
		if _, err := s.Append(context.Background(), fields); err == nil {
			t.Fatal("accepted malformed extraction")
		}
	}
	rows, err := s.Collect(context.Background(), "file", "")
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}

func TestSplitRecursiveLegacyTraversalAndParseFailure(t *testing.T) {
	s := fixture(t)
	root := filepath.Join(s.MemoRoot, "split", "events", "default")
	write(t, filepath.Join(root, "1", "000000000001.json"), `{"text":"nested first","seq":1}`)
	write(t, filepath.Join(root, "1.json"), `{"text":"root second","seq":2}`)
	rows, err := s.Collect(context.Background(), "split", "default")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows from recursive traversal, got %d", len(rows))
	}
	write(t, filepath.Join(root, "2.json"), `{broken`)
	_, err = s.Collect(context.Background(), "split", "default")
	var coded *store.Error
	if !errors.As(err, &coded) || coded.Code != "AIOS_MEMO_STORAGE_JSON_PARSE" {
		t.Fatal(err)
	}
}

func TestAppendNumericDateFallback(t *testing.T) {
	t.Setenv("TZ", "UTC")
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			row := mustAppend(t, s, map[string]any{"storage": backend, "text": "numeric Date fallback", "validAt": 1e-7})
			if row["validAt"] != row["ts"] {
				t.Errorf("%s Append validAt=%v must fall back to ts=%v", backend, row["validAt"], row["ts"])
			}
			persisted, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			if len(persisted) != 1 || persisted[0]["validAt"] != persisted[0]["ts"] {
				t.Errorf("%s persisted wrong fallback: %#v", backend, persisted)
			}
		})
	}
}

func TestAppendLocalTimezoneDate(t *testing.T) {
	if _, err := time.LoadLocation("America/New_York"); err != nil {
		t.Skipf("system tzdata unavailable for America/New_York: %v", err)
	}
	t.Setenv("TZ", "America/New_York")
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			row := mustAppend(t, s, map[string]any{"storage": backend, "text": "local tz admission", "validAt": "2024-01-15T12:00:00"})
			if row["validAt"] != "2024-01-15T17:00:00.000Z" {
				t.Fatalf("%s Append local date=%v; want 2024-01-15T17:00:00.000Z", backend, row["validAt"])
			}
			persisted, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			if got := store.FilterTemporal(persisted, "2024-01-15T16:30:00Z", false); len(got) != 0 {
				t.Fatalf("%s fact visible before validAt: %#v", backend, got)
			}
			if got := store.FilterTemporal(persisted, "2024-01-15T17:30:00Z", false); len(got) != 1 {
				t.Fatalf("%s fact missing after validAt: %#v", backend, got)
			}
		})
	}
}
