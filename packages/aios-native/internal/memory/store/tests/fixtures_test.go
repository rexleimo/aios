package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func fixture(t *testing.T) *store.Store {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(store.Config{
		Workspace:    root,
		Env:          map[string]string{"AIOS_HOME": filepath.Join(root, "test-home")},
		LockTimeout:  300 * time.Millisecond,
		PollInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func mustAppend(t *testing.T, s *store.Store, options map[string]any) store.Event {
	t.Helper()
	row, err := s.Append(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func equalJSON(t *testing.T, got, want any) {
	t.Helper()
	a, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var x, y any
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	if !reflect.DeepEqual(x, y) {
		t.Fatalf("JSON mismatch\ngot:  %s\nwant: %s", a, b)
	}
}

func eventID(e store.Event) string { return fmt.Sprint(e["eventId"]) }
