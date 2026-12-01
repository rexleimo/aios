package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestCapabilitiesIncludesGatewayAndHelpExitsZero(t *testing.T) {
	var out bytes.Buffer
	cmds := commandRegistry(io.NopCloser(strings.NewReader("")), &out)
	if err := cmds["capabilities"].run(context.Background(), nil); err != nil {
		t.Fatalf("capabilities failed: %v", err)
	}
	var payload struct {
		Services []string `json:"services"`
		Commands []string `json:"commands"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if !slices.Contains(payload.Services, "gateway") {
		t.Fatalf("capabilities.services missing gateway: %v", payload.Services)
	}
	if !slices.Contains(payload.Commands, "gateway") {
		t.Fatalf("capabilities.commands missing gateway: %v", payload.Commands)
	}

	out.Reset()
	if err := cmds["gateway"].run(context.Background(), []string{"--help"}); err != nil {
		t.Fatalf("gateway --help failed: %v", err)
	}
	if !strings.Contains(out.String(), "Usage: aios-native gateway") {
		t.Fatalf("unexpected gateway --help output: %q", out.String())
	}
}
