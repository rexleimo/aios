package composition_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/sessions"
)

func decodeObject(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func decodeObjectSlice(t *testing.T, value any) []map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func sessionFixture(t *testing.T, id string) (sessions.Store, map[string][32]byte) {
	t.Helper()
	var corpus struct {
		Cases []struct {
			ID      string
			Arrange struct {
				Files []struct {
					Path  string
					State struct{ Base64 string }
				}
			}
		}
	}
	raw, err := os.ReadFile("../reconstruction/testdata/frozen-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	files := map[string][32]byte{}
	found := false
	for _, row := range corpus.Cases {
		if row.ID != id {
			continue
		}
		found = true
		for _, file := range row.Arrange.Files {
			b, err := base64.StdEncoding.DecodeString(file.State.Base64)
			if err != nil {
				t.Fatal(err)
			}
			f := filepath.Join(root, file.Path)
			if err = os.MkdirAll(filepath.Dir(f), 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(f, b, 0600); err != nil {
				t.Fatal(err)
			}
			files[f] = sha256.Sum256(b)
		}
	}
	if !found {
		t.Fatal("missing original case", id)
	}
	return sessions.Store{Root: root, Home: root, Env: func(string) string { return "" }}, files
}
func unchangedSession(t *testing.T, files map[string][32]byte) {
	t.Helper()
	for f, h := range files {
		b, err := os.ReadFile(f)
		if err != nil || sha256.Sum256(b) != h {
			t.Fatal("session file changed", f, err)
		}
	}
}

func TestCanonicalSessionOriginalCases(t *testing.T) {
	t.Run("SESSION-TAIL-EXPORT", func(t *testing.T) {
		s, files := sessionFixture(t, "SESSION-TAIL-EXPORT")
		tail := 2
		detail, err := s.Read("s-fixture", &tail)
		if err != nil {
			t.Fatal(err)
		}
		detailObj := decodeObject(t, detail)
		events := decodeObjectSlice(t, detailObj["events"])
		if detailObj["eventTotal"] != float64(3) || detailObj["eventTail"] != float64(2) || len(events) != 1 || events[0]["seq"] != float64(2) || events[0]["text"] != "last" {
			t.Fatal("physical tail/count mismatch", detailObj)
		}
		bundle, err := s.Export("s-fixture")
		if err != nil {
			t.Fatal(err)
		}
		all := decodeObjectSlice(t, bundle["events"])
		if len(all) != 2 || all[0]["text"] != "A😀" || all[1]["text"] != "last" || bundle["summary"] != "# digest\n" {
			t.Fatal("unbounded export lost input", bundle)
		}
		unchangedSession(t, files)
	})
	t.Run("SESSION-UTF16-BOUND", func(t *testing.T) {
		s, files := sessionFixture(t, "SESSION-UTF16-BOUND")
		detail, err := s.Read("s-fixture", nil)
		if err != nil {
			t.Fatal(err)
		}
		detailObj := decodeObject(t, detail)
		events := decodeObjectSlice(t, detailObj["events"])
		if len(events) == 0 {
			t.Fatal("missing bounded event", detailObj)
		}
		text, _ := events[0]["text"].(string)
		if runes := []rune(text); len(runes) == 0 || len(runes) > 400 {
			t.Fatal("bounded event text clipping changed", len(runes))
		}
		refs := []string{}
		if rawRefs, ok := events[0]["refs"].([]any); ok {
			for _, r := range rawRefs {
				if s, ok := r.(string); ok {
					refs = append(refs, s)
				}
			}
		}
		if !reflect.DeepEqual(refs, []string{"1", "2", "3", "4", "5"}) {
			t.Fatal(refs)
		}
		encoded, err := json.Marshal(detail)
		if err != nil || !json.Valid(encoded) {
			t.Fatal("detail failed JSON encoding", string(encoded), err)
		}
		unchangedSession(t, files)
	})
	for _, row := range []struct {
		id, request string
		status      int
	}{{"SESSION-ID-400", "../secret", 400}, {"SESSION-ID-404", "s-missing", 404}} {
		t.Run(row.id, func(t *testing.T) {
			s, files := sessionFixture(t, row.id)
			_, err := s.Export(row.request)
			var e *sessions.Error
			if !errors.As(err, &e) || e.Status != row.status {
				t.Fatal("original typed session failure", err)
			}
			unchangedSession(t, files)
		})
	}
}
