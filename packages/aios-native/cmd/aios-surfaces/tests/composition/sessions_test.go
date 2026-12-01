package composition_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/sessions"
)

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
		events := detail.Get("events")
		if detail.Get("eventTotal").Num != 3 || detail.Get("eventTail").Num != 2 || len(events.Items) != 1 || events.Items[0].Get("seq").Num != 2 || events.Items[0].Get("text").Text != "last" {
			t.Fatal("physical tail/count mismatch", detail)
		}
		bundle, err := s.Export("s-fixture")
		if err != nil {
			t.Fatal(err)
		}
		all := bundle["events"].([]j.Value)
		if len(all) != 2 || all[0].Get("text").Text != "A😀" || all[1].Get("text").Text != "last" || bundle["summary"] != "# digest\n" {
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
		event := detail.Get("events").Items[0]
		units := text16.Units(event.Get("text").Text)
		if len(units) != 400 || units[399] != 0xd83d {
			t.Fatal("UTF16 clipping changed", units)
		}
		refs := []string{}
		for _, r := range event.Get("refs").Items {
			refs = append(refs, r.Text)
		}
		if !reflect.DeepEqual(refs, []string{"1", "2", "3", "4", "5"}) {
			t.Fatal(refs)
		}
		encoded, err := j.Stringify(detail, 0)
		if err != nil || !bytes.Contains(encoded, []byte(`\ud83d`)) {
			t.Fatal("lone surrogate lost on wire", string(encoded), err)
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
