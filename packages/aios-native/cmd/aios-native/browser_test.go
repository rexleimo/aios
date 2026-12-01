package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestCapabilitiesIncludesBrowser(t *testing.T) {
	var out bytes.Buffer
	cmds := commandRegistry(io.NopCloser(strings.NewReader("")), &out)
	if err := cmds["capabilities"].run(context.Background(), nil); err != nil {
		t.Fatalf("capabilities failed: %v", err)
	}
	var payload struct {
		SchemaVersion int      `json:"schemaVersion"`
		Runtime       string   `json:"runtime"`
		Services      []string `json:"services"`
		Commands      []string `json:"commands"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if !slices.Contains(payload.Services, "browser") {
		t.Fatalf("capabilities.services missing browser: %v", payload.Services)
	}
	if !slices.Contains(payload.Commands, "browser") {
		t.Fatalf("capabilities.commands missing browser: %v", payload.Commands)
	}
}

func TestBrowserCommandMCPHandshakeAndEOF(t *testing.T) {
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"browser_health","arguments":{}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	cmds := commandRegistry(io.NopCloser(strings.NewReader(input)), &out)

	var usage *usageError
	if err := cmds["browser"].run(context.Background(), []string{"--bad"}); !errors.As(err, &usage) {
		t.Fatalf("expected usageError for extra args, got %v", err)
	}
	if err := cmds["browser"].run(context.Background(), nil); err != nil {
		t.Fatalf("browser command returned error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC responses, got %d: %s", len(lines), out.String())
	}
	if !strings.Contains(lines[0], `"aios-browser-mcp"`) {
		t.Fatalf("initialize missing server name: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"browser_snapshot"`) || !strings.Contains(lines[1], `"browser_challenge_check"`) {
		t.Fatalf("tools/list missing expected browser tools: %s", lines[1])
	}
	var healthResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &healthResp); err != nil || len(healthResp.Result.Content) == 0 {
		t.Fatalf("failed decoding browser_health response: %v (%s)", err, lines[2])
	}
	var health map[string]any
	if err := json.Unmarshal([]byte(healthResp.Result.Content[0].Text), &health); err != nil || health["ok"] != true || health["browserReady"] != false {
		t.Fatalf("unexpected browser_health payload: err=%v payload=%v", err, health)
	}
}
