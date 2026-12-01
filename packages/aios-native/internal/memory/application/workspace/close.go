package workspace

import (
	"bytes"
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
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const CloseCandidateFile = "session-close-memory-candidate.json"

var safeSession = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func NormalizeSessionID(raw any) (string, error) {
	id := orText(raw)
	if id == "" {
		id = "default"
	}
	id = text16.TrimSpace(id)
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
	decoded, err := text16.DecodeOrdered([]byte(raw))
	if err != nil {
		return nil, &text16.ValueError{Name: "SyntaxError", Message: value.JSONError([]byte(raw), err)}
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
			if text, ok := row["text"].(string); ok && text16.TrimSpace(text) != "" {
				summary.LastAssistantContent = store.SliceUTF16(text16.TrimSpace(text), 0, 200)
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
		line = text16.TrimSpace(line)
		if line == "" {
			continue
		}
		raw, err := text16.DecodeOrdered([]byte(line))
		if err != nil || raw == nil {
			return summary
		}
		fields := store.Fields(raw)
		path := property(fields, "path")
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
func BuildCloseCandidate(sessionID string, summary CloseSummary, createdAt string) *text16.Object {
	parts := []string{"Session " + sessionID + " completed."}
	if len(summary.TouchedFiles) > 0 {
		values := make([]string, len(summary.TouchedFiles))
		for i, file := range summary.TouchedFiles {
			if !text16.Nullish(file) {
				values[i] = text16.JSString(file)
			}
		}
		parts = append(parts, "Key files: "+strings.Join(values, ", "))
	}
	if summary.LastAssistantContent != "" {
		parts = append(parts, "Summary: "+summary.LastAssistantContent)
	}
	return text16.Ordered(text16.Field{Key: "schemaVersion", Value: 1}, text16.Field{Key: "kind", Value: "session-close-memory-candidate"}, text16.Field{Key: "candidateId", Value: "session-close:" + sessionID}, text16.Field{Key: "sessionId", Value: sessionID}, text16.Field{Key: "status", Value: "candidate"}, text16.Field{Key: "claimStatus", Value: "candidate"}, text16.Field{Key: "scope", Value: "project_shared"}, text16.Field{Key: "role", Value: "assistant"}, text16.Field{Key: "text", Value: strings.Join(parts, " ")}, text16.Field{Key: "refs", Value: summary.TouchedFiles}, text16.Field{Key: "createdAt", Value: createdAt}, text16.Field{Key: "updatedAt", Value: createdAt}, text16.Field{Key: "promotion", Value: "manual_or_steward"}, text16.Field{Key: "turn", Value: text16.Ordered(text16.Field{Key: "turnType", Value: "side"}, text16.Field{Key: "environment", Value: "session-close"}, text16.Field{Key: "expiryDays", Value: 90})}, text16.Field{Key: "source", Value: text16.Ordered(text16.Field{Key: "kind", Value: "contextdb-session"}, text16.Field{Key: "sessionId", Value: sessionID}, text16.Field{Key: "eventsPath", Value: "l2-events.jsonl"})})
}
func WriteCloseCandidate(ctx context.Context, s *store.Store, sessionID any) (*text16.Object, error) {
	id, err := NormalizeSessionID(sessionID)
	if err != nil {
		return nil, err
	}
	summary := closeSummary(ctx, s, id)
	candidate := BuildCloseCandidate(id, summary, store.FormatISO(time.Now()))
	raw, err := text16.Stringify(candidate)
	if err != nil {
		return nil, err
	}
	var indented bytes.Buffer
	if err = json.Indent(&indented, raw, "", "  "); err != nil {
		return nil, err
	}
	file, err := CloseCandidatePath(s, id)
	if err != nil {
		return nil, err
	}
	if err = files.AtomicText(file, indented.String()+"\n"); err != nil {
		return nil, err
	}
	return candidate, nil
}
