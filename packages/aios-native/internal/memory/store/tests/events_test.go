package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestPublicJSCrossReadWrite(t *testing.T) {
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			req := request(s, "append", backend)
			req["text"] = " JS writes 中文 😀 "
			req["entities"] = []any{" Go ", "Go", "中文"}
			req["evidenceRef"] = "test:receipt"
			req["refs"] = []any{"##abc", "abc", " #later"}
			req["validAt"] = "2024-01-02"
			req["turn"] = map[string]any{"id": "turn"}
			js := oracle(t, req)
			rows, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			equalJSON(t, rows, oracle(t, request(s, "collect", backend)))
			if len(rows) != 1 {
				t.Fatal(rows)
			}
			if eventID(rows[0]) != eventID(js.(map[string]any)) {
				t.Fatal("JS event missing")
			}
			mustAppend(t, s, map[string]any{"storage": backend, "text": "Go writes 😀", "scope": "private", "agent": "Agent-A", "entities": []string{"go"}, "confidence": "high", "evidenceRef": "command:test", "refs": []string{"#abc"}})
			rows, err = s.Collect(context.Background(), backend, "")
			if err != nil {
				t.Fatal(err)
			}
			equalJSON(t, rows, oracle(t, request(s, "collect", backend)))
			if len(rows) != 2 {
				t.Fatal(rows)
			}
			if backend == "split" {
				if _, err = os.Stat(filepath.Join(s.MemoRoot, "split", "events", "default", "000000000002.json")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestLegacyNormalizationDifferential(t *testing.T) {
	s := fixture(t)
	rows := []any{map[string]any{"text": " legacy ", "spaceName": " Some / Space ", "memoryScope": "private", "agentNamespace": " Agent-X ", "seq": 3, "refs": []any{"##a", "a", false, 42}, "entities": []any{" A ", "A", false, map[string]any{"k": "v"}}, "confidence": " HIGH ", "evidence_ref": " fixture:evidence ", "ts": "2024-01-01T12:00:00+02:00", "supersedes": []any{" a ", "a", ""}, "supersedeDenied": []any{map[string]any{"eventId": "bad"}}}, map[string]any{"text": "legacy second", "provenance": map[string]any{"trust": "runtime_attested", "producerType": "agent", "agentId": "AGENT"}, "evidenceRef": []any{"must", "drop"}}, map[string]any{"kind": "other", "text": "not memo"}, false, nil}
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
	req := request(s, "collect", "file")
	req["space"] = ""
	equalJSON(t, got, oracle(t, req))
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
			folded := store.FilterTemporal(rows, "", true)
			for _, e := range folded {
				if eventID(e) == eventID(shared) && e["invalidAt"] != nil {
					t.Fatal("candidate retired shared fact")
				}
			}
			equalJSON(t, rows, oracle(t, request(s, "collect", backend)))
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
	equalJSON(t, rows, oracle(t, request(s, "collect", "split")))
	write(t, filepath.Join(root, "2.json"), `{broken`)
	_, err = s.Collect(context.Background(), "split", "default")
	var coded *store.Error
	if !errors.As(err, &coded) || coded.Code != "AIOS_MEMO_STORAGE_JSON_PARSE" {
		t.Fatal(err)
	}
}

func TestDateFollowupAppendNumericDate(t *testing.T) {
	t.Setenv("TZ", "UTC")
	t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(t.TempDir(), "absent-icu"))
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			fields := map[string]any{"storage": backend, "text": "numeric Date fallback", "validAt": 1e-7}
			row := mustAppend(t, s, fields)
			if row["validAt"] != row["ts"] {
				t.Errorf("DATE_FOLLOWUP_ASSERTION F3: %s Append validAt=%v must equal its own ts=%v", backend, row["validAt"], row["ts"])
			}
			persisted, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal("DATE_FOLLOWUP_INFRA: persisted consumer read", err)
			}
			if len(persisted) != 1 || persisted[0]["validAt"] != persisted[0]["ts"] {
				t.Errorf("DATE_FOLLOWUP_ASSERTION F3: %s persisted wrong fallback: %#v", backend, persisted)
			}
			req := request(s, "append", backend)
			req["text"], req["validAt"] = "independent shipped JS fallback", 1e-7
			want := oracle(t, req).(map[string]any)
			if want["validAt"] != want["ts"] {
				t.Fatal("DATE_FOLLOWUP_INFRA: shipped Append fallback oracle changed", want)
			}
			t.Logf("DATE_FOLLOWUP_APPEND backend=%s Go(validAt=%v ts=%v) JS(validAt=%v ts=%v)", backend, row["validAt"], row["ts"], want["validAt"], want["ts"])
		})
	}
}

func TestDateFollowupAppendHistoricalDate(t *testing.T) {
	t.Setenv("TZ", "Africa/Accra")
	t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(t.TempDir(), "absent-icu"))
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			fields := map[string]any{"storage": backend, "text": "historical admission", "validAt": "1900-01-01T12:00:00"}
			row := mustAppend(t, s, fields)
			if row["validAt"] != "1900-01-01T12:16:08.000Z" {
				t.Errorf("DATE_FOLLOWUP_ASSERTION F1: %s Append historical date=%v", backend, row["validAt"])
			}
			persisted, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal("DATE_FOLLOWUP_INFRA: historical persisted read", err)
			}
			if got := store.FilterTemporal(persisted, "1900-01-01T12:10:00Z", false); len(got) != 0 {
				t.Errorf("DATE_FOLLOWUP_ASSERTION F1: %s persisted historical fact wrongly included: %#v", backend, got)
			}
			req := request(s, "append", backend)
			req["text"], req["validAt"] = "independent shipped JS historical admission", fields["validAt"]
			want := oracle(t, req).(map[string]any)
			if want["validAt"] != "1900-01-01T12:16:08.000Z" {
				t.Fatal("DATE_FOLLOWUP_INFRA: shipped historical Append oracle changed", want)
			}
			t.Logf("DATE_FOLLOWUP_APPEND backend=%s Go=%v JS=%v", backend, row["validAt"], want["validAt"])
		})
	}
}
