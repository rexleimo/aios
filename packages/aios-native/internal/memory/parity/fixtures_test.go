package parity

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func fixture(t *testing.T, storage string) *store.Store {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1", "AIOS_ICU_LIBRARY_DIR": os.Getenv("AIOS_ICU_LIBRARY_DIR")}})
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(s.MemoRoot, "config.json"), `{"active":"`+storage+`"}`)
	return s
}

func put(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func nodeJSON(t *testing.T, input any, script string, target any) {
	t.Helper()
	encoded, err := text16.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `let raw='';process.stdin.setEncoding('utf8');for await(const part of process.stdin)raw+=part;const input=JSON.parse(raw);`+script)
	command.Stdin = bytes.NewReader(encoded)
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node oracle: %v: %s", err, raw)
	}
	if err := text16.Unmarshal(raw, target); err != nil {
		t.Fatalf("oracle JSON: %v: %s", err, raw)
	}
}
