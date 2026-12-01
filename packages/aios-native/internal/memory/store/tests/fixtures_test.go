package store_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func fixture(t *testing.T) *store.Store {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_HOME": filepath.Join(root, "test-home"), "AIOS_ICU_LIBRARY_DIR": os.Getenv("AIOS_ICU_LIBRARY_DIR")}, LockTimeout: 300 * time.Millisecond, PollInterval: time.Millisecond})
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
func oracleCommand(t *testing.T, ctx context.Context, request map[string]any) *exec.Cmd {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal("Node required for public JS differential tests:", err)
	}
	cmd := exec.CommandContext(ctx, "node", "oracle.mjs")
	requestData, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdin = bytes.NewReader(append(requestData, '\n'))
	return cmd
}
func oracle(t *testing.T, request map[string]any) any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := oracleCommand(t, ctx, request)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("JS oracle: %v\n%s", err, output)
	}
	var response struct {
		Result any `json:"result"`
	}
	if err = json.Unmarshal(bytes.TrimSpace(output), &response); err != nil {
		t.Fatalf("oracle decode: %v\n%s", err, output)
	}
	return response.Result
}
func request(s *store.Store, action, storage string) map[string]any {
	return map[string]any{"action": action, "workspaceRoot": s.WorkspaceRoot, "storage": storage, "space": "default", "env": map[string]string{"AIOS_HOME": s.LookupEnv("AIOS_HOME")}}
}
func decodedRows(t *testing.T, value any) []store.Event {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var rows []store.Event
	if err = json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}
func eventID(e store.Event) string { return fmt.Sprint(e["eventId"]) }
