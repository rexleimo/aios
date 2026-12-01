package team_test

import (
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("TEAM_INVOKE_FIXTURE") == "1" {
		raw, _ := json.Marshal(map[string]any{"args": os.Args[1:], "cwd": func() string { p, _ := os.Getwd(); return p }()})
		if file := os.Getenv("TEAM_INVOKE_OBSERVATION"); file != "" {
			if err := os.WriteFile(file, raw, 0600); err != nil {
				os.Exit(5)
			}
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"schemaVersion": 1, "status": "completed", "fromRole": "planner", "toRole": "complete", "taskTitle": "synthetic", "contextSummary": "Go fixture observed executable prompt", "findings": []string{strings.Repeat("owned fixture observation ", 300)}, "filesTouched": []string{}, "openQuestions": []string{}, "recommendations": []string{}})
		return
	}
	os.Exit(m.Run())
}
