// Test utility: unchanged external Rex public transport, fixture roots only.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type config struct{ Parent, Root, Nonce, Runtime, Entry string }

func main() {
	if process.Worker() {
		return
	}
	if len(os.Args) != 2 {
		fail("fixture config required")
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fail(err.Error())
	}
	var c config
	if json.Unmarshal(raw, &c) != nil {
		fail("invalid fixture config")
	}
	parent, _ := filepath.Abs(c.Parent)
	root, _ := filepath.Abs(c.Root)
	if c.Nonce == "" || !strings.HasPrefix(root, parent+string(os.PathSeparator)) {
		fail("fixture root ownership mismatch")
	}
	marker, err := os.ReadFile(filepath.Join(c.Parent, ".owner.json"))
	if err != nil {
		fail("fixture parent owner missing")
	}
	var owner struct{ Nonce string }
	if json.Unmarshal(marker, &owner) != nil || owner.Nonce != c.Nonce {
		fail("fixture nonce mismatch")
	}
	var request struct {
		Operation string          `json:"operation"`
		Params    json.RawMessage `json:"params"`
	}
	if json.NewDecoder(os.Stdin).Decode(&request) != nil {
		fail("invalid request")
	}
	switch request.Operation {
	case "request.evaluate", "workflow.standalone.start", "workflow.find", "workflow.read", "workflow.submit", "evidence.validate":
	default:
		fail("operation not admitted by authority fixture")
	}
	client, err := rex.NewClient(rex.Config{Executable: c.Runtime, Args: []string{c.Entry}, Root: root, Timeout: 10 * time.Second})
	if err != nil {
		fail(err.Error())
	}
	result, err := client.Call(context.Background(), request.Operation, request.Params)
	if err != nil {
		json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": false, "error": err.Error(), "type": fmt.Sprintf("%T", err), "fixtureRoot": root})
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": true, "result": result, "rawResultBase64": base64.StdEncoding.EncodeToString(result), "fixtureRoot": root})
}
func fail(message string) {
	json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": false, "error": message})
	os.Exit(2)
}
