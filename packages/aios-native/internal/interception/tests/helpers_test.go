package interception_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	i "github.com/rexleimo/aios/packages/aios-native/internal/interception"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

const fixedClock = "2026-11-27T00:00:00.000Z"

type oracleCase struct {
	Operation string `json:"operation"`
	InputJSON string `json:"inputJSON"`
	Workspace string `json:"workspace"`
}
type oracleResult struct {
	ValueJSON string `json:"valueJSON"`
	Error     string `json:"error"`
}

func oracle(t *testing.T, cases []oracleCase) []oracleResult {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	script := filepath.Join(filepath.Dir(file), "oracle", "oracle.mjs")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script)
	body, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdin = bytes.NewReader(body)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("Node oracle: %v %s", err, stderr.String())
	}
	var result struct {
		Node    string         `json:"node"`
		Results []oracleResult `json:"results"`
	}
	if err = json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	t.Logf("public oracle %s: %d cases", result.Node, len(cases))
	return result.Results
}
func parse(t *testing.T, s string) j.Value {
	t.Helper()
	v, e := j.Parse([]byte(s))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func encode(t *testing.T, v j.Value) string {
	t.Helper()
	b, e := j.Stringify(v, 0)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func object(t *testing.T, s string, fields ...j.Member) string {
	t.Helper()
	v := parse(t, s)
	for _, f := range fields {
		v.Set(f.Key, f.Value)
	}
	return encode(t, v)
}
func checkJSON(t *testing.T, actual []byte, expected string) {
	t.Helper()
	a := encode(t, parse(t, string(actual)))
	b := encode(t, parse(t, expected))
	if a != b {
		t.Fatalf("actual:   %s\nexpected: %s", a, b)
	}
}
func files(t *testing.T, root string) map[string]string {
	t.Helper()
	values := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		values[rel] = string(body)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return values
}
func compareFiles(t *testing.T, goRoot, nodeRoot string) {
	t.Helper()
	actual, expected := files(t, goRoot), files(t, nodeRoot)
	if len(actual) != len(expected) {
		t.Fatalf("file count Go=%d Node=%d", len(actual), len(expected))
	}
	for name, body := range expected {
		if actual[name] != body {
			t.Fatalf("file %s bytes differ\nGo: %s\nJS: %s", name, actual[name], body)
		}
	}
}
func differential(t *testing.T, operation, input string, store bool) {
	t.Helper()
	goRoot, nodeRoot := t.TempDir(), t.TempDir()
	input = `{"now":"` + fixedClock + `",` + strings.TrimSpace(input)[1:]
	expected := oracle(t, []oracleCase{{operation, input, nodeRoot}})[0]
	actual, err := i.Transform(context.Background(), operation, []byte(input), goRoot)
	if expected.Error != "" {
		if err == nil {
			t.Fatalf("expected oracle error %q; actual %s", expected.Error, actual)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	checkJSON(t, actual, expected.ValueJSON)
	if store {
		compareFiles(t, goRoot, nodeRoot)
	}
}
