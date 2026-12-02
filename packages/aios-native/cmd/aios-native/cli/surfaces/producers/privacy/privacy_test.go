package privacy_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/privacy"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

func TestPrivacyInitNormalizationAndPreservation(t *testing.T) {
	t.Run("fresh-defaults-and-trailing-newline", func(t *testing.T) {
		workspace := t.TempDir()
		target := filepath.Join(workspace, "privacy.json")
		svc := p.Service{Home: workspace, Path: target}
		if err := svc.Install(context.Background(), l.Options{}); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(string(raw), "\n") {
			t.Fatal("expected trailing newline in written privacy config")
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc["enabled"] != true || doc["mode"] != "regex" {
			t.Fatalf("unexpected defaults: %#v", doc)
		}
		ollama := doc["ollama"].(map[string]any)
		if ollama["enabled"] != false || ollama["model"] != "qwen3.5:4b" || ollama["timeoutMs"] != float64(12000) {
			t.Fatalf("unexpected ollama defaults: %#v", ollama)
		}
		if err := svc.Doctor(context.Background(), l.Options{}); err != nil {
			t.Fatalf("doctor rejected valid config: %v", err)
		}
	})

	t.Run("hybrid-preserves-user-fields-and-coerces-timeout", func(t *testing.T) {
		workspace := t.TempDir()
		target := filepath.Join(workspace, "privacy.json")
		input := `{"enabled":false,"mode":"hybrid","user":"keep","ollama":{"enabled":true,"timeoutMs":"3.9","model":" local "}}`
		if err := os.WriteFile(target, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := (p.Service{Home: workspace, Path: target}).Install(context.Background(), l.Options{}); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc["enabled"] != true || doc["mode"] != "hybrid" || doc["user"] != "keep" {
			t.Fatalf("hybrid merge mismatch: %#v", doc)
		}
		ollama := doc["ollama"].(map[string]any)
		if ollama["enabled"] != true || ollama["timeoutMs"] != float64(3) || ollama["model"] != "local" {
			t.Fatalf("ollama normalization mismatch: %#v", ollama)
		}
	})

	t.Run("invalid-mode-null-sections-and-coerced-patterns", func(t *testing.T) {
		workspace := t.TempDir()
		target := filepath.Join(workspace, "privacy.json")
		input := `{"protectPatterns":[" custom ",0,false,null,{}],"mode":"bad","ollama":null,"enforcement":false}`
		if err := os.WriteFile(target, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := (p.Service{Home: workspace, Path: target}).Install(context.Background(), l.Options{}); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc["mode"] != "regex" {
			t.Fatalf("invalid mode not reset to regex: %#v", doc["mode"])
		}
		wantPatterns := []any{"custom", "0", "false", "null", "[object Object]"}
		if !reflect.DeepEqual(doc["protectPatterns"], wantPatterns) {
			t.Fatalf("protectPatterns=%#v want=%#v", doc["protectPatterns"], wantPatterns)
		}
		if _, ok := doc["ollama"].(map[string]any); !ok {
			t.Fatalf("null ollama not restored to default object: %#v", doc["ollama"])
		}
		if _, ok := doc["enforcement"].(map[string]any); !ok {
			t.Fatalf("boolean enforcement not restored to default object: %#v", doc["enforcement"])
		}
	})

	t.Run("boolean-timeout-and-numeric-enforcement-coercion", func(t *testing.T) {
		workspace := t.TempDir()
		target := filepath.Join(workspace, "privacy.json")
		input := `{"ollama":{"timeoutMs":true},"enforcement":{"detectSensitiveContent":0}}`
		if err := os.WriteFile(target, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := (p.Service{Home: workspace, Path: target}).Install(context.Background(), l.Options{}); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		ollama := doc["ollama"].(map[string]any)
		if ollama["timeoutMs"] != float64(1) {
			t.Fatalf("boolean true timeoutMs should coerce to 1, got %#v", ollama["timeoutMs"])
		}
		enforcement := doc["enforcement"].(map[string]any)
		if enforcement["detectSensitiveContent"] != false || enforcement["requiredForSensitiveFiles"] != true || enforcement["blockWhenGuardDisabled"] != true {
			t.Fatalf("enforcement coercion mismatch: %#v", enforcement)
		}
	})
}

func TestPrivacyMalformedInputAndPreview(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "privacy.json")
	if err := os.WriteFile(file, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	s := p.Service{Home: root, Path: file}
	if err := s.Install(context.Background(), l.Options{DryRun: true}); err != nil {
		t.Fatal(err)
	}
	err := s.Install(context.Background(), l.Options{})
	if err == nil || !strings.Contains(err.Error(), "Invalid JSON in ") {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != "{broken" {
		t.Fatal("invalid config overwritten")
	}
}
