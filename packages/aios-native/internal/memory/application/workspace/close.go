package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

const CloseCandidateFile = "session-close-memory-candidate.json"

var safeSession = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func NormalizeSessionID(raw any) (string, error) {
	id := orText(raw)
	if id == "" {
		id = "default"
	}
	id = trimSpace(id)
	if id == "" {
		id = "default"
	}
	if !safeSession.MatchString(id) {
		return "", fmt.Errorf("unsafe sessionId: use only letters, numbers, dot, underscore, or dash")
	}
	return id, nil
}
func CloseCandidatePath(s *store.Store, sessionID any) (string, error) {
	id, err := NormalizeSessionID(sessionID)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.ContextRoot(true), "sessions", id, CloseCandidateFile), nil
}
func ReadCloseCandidate(s *store.Store, sessionID any) (any, error) {
	file, err := CloseCandidatePath(s, sessionID)
	if err != nil {
		return nil, err
	}
	raw, err := files.ReadRequired(file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var decoded any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil, fmt.Errorf("%s", value.JSONError([]byte(raw), err))
	}
	return decoded, nil
}

type CloseSummary struct {
	LastAssistantContent string
	TouchedFiles         []any
}

func closeSummary(ctx context.Context, s *store.Store, id string) CloseSummary {
	summary := CloseSummary{TouchedFiles: []any{}}
	events, err := files.DefaultReader.ReadJSONL(ctx, filepath.Join(s.ContextRoot(true), "sessions", id, "l2-events.jsonl"), true)
	if err == nil {
		for i := len(events.Events) - 1; i >= 0; i-- {
			if events.Events[i] == nil {
				break
			}
			row := store.Fields(events.Events[i])
			if row["role"] != "assistant" {
				continue
			}
			if text, ok := row["text"].(string); ok && trimSpace(text) != "" {
				summary.LastAssistantContent = store.SliceUTF16(trimSpace(text), 0, 200)
				break
			}
		}
	}
	// This is the sidecar's read projection only: ledger recording, workspace
	// snapshots and finalizer idempotence remain owned by the session subsystem.
	ledger, err := files.ReadRequired(filepath.Join(s.StateRoot, "sessions", id, "changed-files.jsonl"))
	if os.IsNotExist(err) {
		return summary
	}
	if err != nil {
		return summary
	}
	paths := []any{}
	seen := map[string]bool{}
	for _, line := range strings.Split(ledger, "\n") {
		line = trimSpace(line)
		if line == "" {
			continue
		}
		var raw any
		if err := json.Unmarshal([]byte(line), &raw); err != nil || raw == nil {
			return summary
		}
		fields := store.Fields(raw)
		path := fields["path"]
		if text, ok := path.(string); ok {
			if !seen[text] {
				seen[text] = true
				paths = append(paths, text)
			}
		} else {
			paths = append(paths, path)
		}
	}
	if len(paths) > 1 {
		for _, path := range paths {
			if _, ok := path.(string); !ok {
				return summary
			}
		}
		u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
		if err != nil {
			return summary
		}
		sort.SliceStable(paths, func(i, j int) bool { return u.Compare(paths[i].(string), paths[j].(string)) < 0 })
		err = u.Err()
		u.Close()
		if err != nil {
			return summary
		}
	}
	summary.TouchedFiles = paths
	return summary
}
func BuildCloseCandidate(sessionID string, summary CloseSummary, createdAt string) map[string]any {
	parts := []string{"Session " + sessionID + " completed."}
	if len(summary.TouchedFiles) > 0 {
		values := make([]string, len(summary.TouchedFiles))
		for i, file := range summary.TouchedFiles {
			if file != nil {
				values[i] = jsString(file)
			}
		}
		parts = append(parts, "Key files: "+strings.Join(values, ", "))
	}
	if summary.LastAssistantContent != "" {
		parts = append(parts, "Summary: "+summary.LastAssistantContent)
	}
	return map[string]any{
		"schemaVersion": 1,
		"kind":          "session-close-memory-candidate",
		"candidateId":   "session-close:" + sessionID,
		"sessionId":     sessionID,
		"status":        "candidate",
		"claimStatus":   "candidate",
		"scope":         "project_shared",
		"role":          "assistant",
		"text":          strings.Join(parts, " "),
		"refs":          summary.TouchedFiles,
		"createdAt":     createdAt,
		"updatedAt":     createdAt,
		"promotion":     "manual_or_steward",
		"turn": map[string]any{
			"turnType":    "side",
			"environment": "session-close",
			"expiryDays":  90,
		},
		"source": map[string]any{
			"kind":       "contextdb-session",
			"sessionId":  sessionID,
			"eventsPath": "l2-events.jsonl",
		},
	}
}
func WriteCloseCandidate(ctx context.Context, s *store.Store, sessionID any) (map[string]any, error) {
	id, err := NormalizeSessionID(sessionID)
	if err != nil {
		return nil, err
	}
	summary := closeSummary(ctx, s, id)
	candidate := BuildCloseCandidate(id, summary, store.FormatISO(time.Now()))
	indented, err := json.MarshalIndent(candidate, "", "  ")
	if err != nil {
		return nil, err
	}
	file, err := CloseCandidatePath(s, id)
	if err != nil {
		return nil, err
	}
	if err = files.AtomicText(file, string(indented)+"\n"); err != nil {
		return nil, err
	}
	return candidate, nil
}
