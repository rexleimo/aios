// Command memory-aging-report evaluates the access-weighted aging shadow gate
// against a workspace's canonical Memo ledger without mutating any memory.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/aging"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	memindex "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/index"
)

func text(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func parseTime(raw string) time.Time {
	raw = strings.TrimSpace(store.NormalizeISO(raw))
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t
	}
	return time.Time{}
}

func tier(refs []string) string {
	for _, ref := range refs {
		value := strings.ToLower(strings.TrimSpace(ref))
		if value == "pinned" || value == "kind:pinned" {
			return "pinned"
		}
		if value == "handoff" || value == "kind:handoff" {
			return "handoff"
		}
	}
	return ""
}

func main() {
	workspace := flag.String("workspace", ".", "workspace root containing .aios/memo")
	storage := flag.String("storage", "file", "memo storage")
	nowRaw := flag.String("now", "", "evaluation timestamp (default current UTC)")
	flag.Parse()
	root, err := filepath.Abs(*workspace)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	now := time.Now().UTC()
	if *nowRaw != "" {
		parsed := parseTime(*nowRaw)
		if parsed.IsZero() {
			fmt.Fprintln(os.Stderr, "invalid --now timestamp")
			os.Exit(1)
		}
		now = parsed
	}
	s, err := store.Open(store.Config{Workspace: root})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	events, err := s.Collect(context.Background(), *storage, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	stats := map[string]memindex.AccessStat{}
	if idx, openErr := memindex.Open(s.MemoRoot); openErr == nil {
		if rows, statErr := idx.AccessStats(context.Background()); statErr == nil {
			stats = rows
		}
		_ = idx.Close()
	}
	input := make([]aging.ShadowEvent, 0, len(events))
	for _, event := range events {
		id := text(event["eventId"])
		refs := store.Refs(event["refs"])
		updated := parseTime(text(event["validAt"]))
		if updated.IsZero() {
			updated = parseTime(text(event["ts"]))
		}
		stat := stats[id]
		lastAccess := parseTime(stat.LastAccess)
		input = append(input, aging.ShadowEvent{
			EventID:      id,
			Scope:        text(event["scope"]),
			Tier:         tier(refs),
			LastUpdated:  updated,
			AccessCount:  stat.Count,
			LastAccessed: lastAccess,
		})
	}
	report := aging.EvaluateShadowReport(input, now)
	encoded, err := json.MarshalIndent(map[string]any{
		"workspace":      root,
		"evaluatedAt":    now.Format(time.RFC3339),
		"sourceEvents":   len(events),
		"accessedEvents": len(stats),
		"shadow":         report,
	}, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(encoded))
}
