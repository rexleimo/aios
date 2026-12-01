package rex

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) >= 3 && os.Args[1] == "--rex-fixture" {
		runFixture(os.Args[2])
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runFixture(mode string) {
	var input request
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		os.Exit(2)
	}
	result := map[string]any{
		"schemaVersion": 1, "kind": "rex.api-response.v1", "operation": input.Operation,
		"ok": true, "result": json.RawMessage(input.Params),
	}
	switch mode {
	case "hold":
		time.Sleep(time.Minute)
	case "oversize":
		block := bytes.Repeat([]byte("x"), 65536)
		for i := 0; i < OutputLimit/len(block)+1; i++ {
			_, _ = os.Stdout.Write(block)
		}
	case "diagnostic-overflow":
		_, _ = io.WriteString(os.Stderr, strings.Repeat("x", diagnosticLimit+1))
	case "private-diagnostic":
		_, _ = io.WriteString(os.Stderr, "secret-diagnostic-value")
		_, _ = io.WriteString(os.Stdout, "secret-response-value")
	case "error":
		delete(result, "result")
		result["ok"] = false
		result["error"] = map[string]any{"name": "TypeError", "message": "invalid operation", "code": "INVALID_OPERATION"}
		_ = json.NewEncoder(os.Stdout).Encode(result)
		os.Exit(1)
	case "wrong-operation":
		result["operation"] = "other.operation"
		_ = json.NewEncoder(os.Stdout).Encode(result)
	case "missing-ok":
		delete(result, "ok")
		_ = json.NewEncoder(os.Stdout).Encode(result)
	case "trailing":
		_ = json.NewEncoder(os.Stdout).Encode(result)
		_, _ = io.WriteString(os.Stdout, "{}")
	case "contradictory":
		result["error"] = map[string]any{"name": "Error", "message": "contradiction"}
		_ = json.NewEncoder(os.Stdout).Encode(result)
	case "nonzero-success":
		_ = json.NewEncoder(os.Stdout).Encode(result)
		os.Exit(3)
	default:
		_ = json.NewEncoder(os.Stdout).Encode(result)
	}
}

func fixtureClient(t *testing.T, mode string, timeout time.Duration) *Client {
	t.Helper()
	client, err := NewClient(Config{
		Executable: os.Args[0], Args: []string{"--rex-fixture", mode},
		Root: t.TempDir(), Timeout: timeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}
