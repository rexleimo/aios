package parity

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory"
)

func TestMemoryWriteDoesNotEchoSecretsAndReturnsRedactionReceipt(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s := fixture(t, storage)
			t.Setenv("AIOS_PROJECT_STATE_DIR", s.StateRoot)
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			service, err := memory.NewService(s.WorkspaceRoot)
			if err != nil {
				t.Fatal(err)
			}
			secret := "sk-" + "proj-abcdefghijklmnopqrstuvwxyz"
			keyBody := "MIIEtruncated-secret-body"
			text := "remember " + secret + "\r\n-----BEGIN RSA " + "PRIVATE KEY-----\r\n" + keyBody + "\r\n"
			arguments, err := json.Marshal(map[string]any{"text": text})
			if err != nil {
				t.Fatal(err)
			}
			result, rpcErr := service.Call(context.Background(), "memory_write", arguments)
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			message := responseText(t, result)
			if strings.Contains(message, secret) || strings.Contains(message, keyBody) {
				t.Fatalf("write response echoed secret: %q", message)
			}
			if !strings.Contains(message, "[REDACTED:api_key]") || !strings.Contains(message, "[REDACTED:private_key]") {
				t.Fatalf("write response missing sanitized text: %q", message)
			}
			if !strings.Contains(message, "redactions=[") || !strings.Contains(message, `"kind":"api_key"`) || !strings.Contains(message, `"kind":"private_key"`) {
				t.Fatalf("write response missing redaction receipt: %q", message)
			}
		})
	}
}
