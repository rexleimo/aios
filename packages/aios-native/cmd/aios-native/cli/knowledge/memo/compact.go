package memo

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/aging"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	memindex "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/index"
)

type compactionPreview struct {
	EventID   string   `json:"eventId"`
	Compacted string   `json:"compacted"`
	Tokens    []string `json:"tokens"`
	Digest    string   `json:"digest"`
	Score     float64  `json:"score"`
	Applied   bool     `json:"applied"`
	CreatedID string   `json:"createdEventId,omitempty"`
}

func eventString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func parseEventTime(v any) time.Time {
	raw := strings.TrimSpace(store.NormalizeISO(v))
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

func refValue(refs []string, prefix string) string {
	for _, ref := range refs {
		if strings.HasPrefix(ref, prefix) {
			return strings.TrimPrefix(ref, prefix)
		}
	}
	return ""
}

func hasCompactionMarker(refs []string) bool {
	for _, ref := range refs {
		if ref == "compacted" || ref == "source:compaction" || ref == "source:restore" ||
			strings.HasPrefix(ref, "compactionOf:") || strings.HasPrefix(ref, "restoredFromCompaction:") {
			return true
		}
	}
	return false
}

func eventTier(refs []string) string {
	for _, ref := range refs {
		v := strings.ToLower(strings.TrimSpace(ref))
		if v == "pinned" || v == "kind:pinned" {
			return "pinned"
		}
		if v == "handoff" || v == "kind:handoff" {
			return "handoff"
		}
	}
	return ""
}

func (c *command) compactionStats() map[string]memindex.AccessStat {
	idx, err := memindex.Open(c.s.MemoRoot)
	if err != nil {
		return map[string]memindex.AccessStat{}
	}
	defer idx.Close()
	stats, err := idx.AccessStats(c.ctx)
	if err != nil {
		return map[string]memindex.AccessStat{}
	}
	return stats
}

func (c *command) compact(argv []string) error {
	positionals, f, err := c.splitFlags(argv)
	if err != nil {
		return err
	}
	if len(positionals) == 0 || positionals[0] != "compact" {
		return usage("Usage: memo compact [--apply] [--dry-run] [--scope NAME] [--json]")
	}
	storage, err := c.storage()
	if err != nil {
		return err
	}
	events, err := c.s.Collect(c.ctx, storage, "")
	if err != nil {
		return err
	}
	compactedOriginals := map[string]bool{}
	for _, event := range events {
		if orig := refValue(store.Refs(event["refs"]), "compactionOf:"); orig != "" {
			compactedOriginals[orig] = true
		}
	}
	superseded := map[string]bool{}
	for _, row := range store.FilterTemporal(events, "", true) {
		if eventString(row["supersededBy"]) != "" {
			superseded[eventString(row["eventId"])] = true
		}
	}
	archived, err := recall.ArchivedEventIDs(c.ctx, c.s)
	if err != nil {
		return err
	}
	stats := c.compactionStats()
	now := time.Now().UTC()
	previews := []compactionPreview{}
	for _, event := range events {
		id := eventString(event["eventId"])
		if id == "" || compactedOriginals[id] || superseded[id] || archived[id] {
			continue
		}
		refs := store.Refs(event["refs"])
		if aging.IsCompactionProtected(refs) || hasCompactionMarker(refs) {
			continue
		}
		scope := eventString(event["scope"])
		if f.scope != "" && scope != f.scope {
			continue
		}
		tier := eventTier(refs)
		body := eventString(event["text"])
		if body == "" {
			continue
		}
		lastUpdated := parseEventTime(event["validAt"])
		if lastUpdated.IsZero() {
			lastUpdated = parseEventTime(event["ts"])
		}
		stat := stats[id]
		lastAccess := parseEventTime(stat.LastAccess)
		cfg := aging.ConfigFor(scope, tier)
		score := aging.Score(aging.Input{
			Salience:     1.0,
			LastUpdated:  lastUpdated,
			AccessCount:  stat.Count,
			LastAccessed: lastAccess,
			Now:          now,
			Config:       cfg,
		})
		if !aging.IsCold(score) {
			continue
		}
		compacted := aging.Compact(body)
		if compacted.Text == "" || compacted.Text == body {
			continue
		}
		preview := compactionPreview{EventID: id, Compacted: compacted.Text, Tokens: compacted.Tokens, Digest: compacted.Digest, Score: score}
		if f.apply {
			refsCopy := append([]string{}, refs...)
			refsCopy = append(refsCopy, "compacted", "source:compaction", "compactionOf:"+id, "compactionDigest:"+compacted.Digest)
			record, appendErr := c.s.Append(c.ctx, map[string]any{
				"storage":      storage,
				"space":        eventString(event["space"]),
				"text":         compacted.Text,
				"refs":         refsCopy,
				"scope":        scope,
				"agent":        eventString(event["agent"]),
				"supersedes":   []string{id},
				"source":       "compaction",
				"trustChannel": "cli",
			})
			if appendErr != nil {
				return appendErr
			}
			preview.Applied = true
			preview.CreatedID = eventString(record["eventId"])
		}
		previews = append(previews, preview)
	}
	if f.json {
		encoded, err := json.MarshalIndent(map[string]any{"applied": f.apply, "count": len(previews), "items": previews}, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(c.config.Output, string(encoded))
		return err
	}
	mode := "Dry run"
	if f.apply {
		mode = "Applied"
	}
	c.log(fmt.Sprintf("%s: %d cold memories eligible for compaction", mode, len(previews)))
	for _, item := range previews {
		c.log(fmt.Sprintf("- %s score=%.4f tokens=%d%s", item.EventID, item.Score, len(item.Tokens), map[bool]string{true: " created=" + item.CreatedID, false: ""}[item.Applied]))
	}
	return nil
}

func (c *command) restore(argv []string) error {
	positionals, f, err := c.splitFlags(argv)
	if err != nil {
		return err
	}
	if len(positionals) < 2 || positionals[0] != "restore" {
		return usage("Usage: memo restore <eventId> [--json]")
	}
	targetID := trim(positionals[1])
	storage, err := c.storage()
	if err != nil {
		return err
	}
	events, err := c.s.Collect(c.ctx, storage, "")
	if err != nil {
		return err
	}
	byID := map[string]store.Event{}
	compactionByOriginal := map[string]store.Event{}
	for _, event := range events {
		id := eventString(event["eventId"])
		if id != "" {
			byID[id] = event
		}
		if orig := refValue(store.Refs(event["refs"]), "compactionOf:"); orig != "" {
			compactionByOriginal[orig] = event
		}
	}
	target, ok := byID[targetID]
	if !ok {
		return &Error{"AIOS_MEMO_NOT_FOUND", "memo event not found: " + targetID}
	}
	original := target
	compactionID := eventString(target["eventId"])
	if origID := refValue(store.Refs(target["refs"]), "compactionOf:"); origID != "" {
		found, exists := byID[origID]
		if !exists {
			return &Error{"AIOS_MEMO_NOT_FOUND", "original memo event not found: " + origID}
		}
		original = found
	} else if compacted, exists := compactionByOriginal[targetID]; exists {
		compactionID = eventString(compacted["eventId"])
	} else {
		return &Error{"AIOS_MEMO_USAGE", "event has no compaction to restore: " + targetID}
	}
	originalText := eventString(original["text"])
	expectedDigest := refValue(store.Refs(target["refs"]), "compactionDigest:")
	if expectedDigest == "" {
		expectedDigest = refValue(store.Refs(byID[compactionID]["refs"]), "compactionDigest:")
	}
	if expectedDigest != "" && expectedDigest != aging.Digest(strings.TrimSpace(originalText)) {
		return &Error{"AIOS_MEMO_DIGEST_MISMATCH", "original event digest does not match compaction receipt"}
	}
	sanitized, err := safety.SanitizeIngress(originalText, safety.Options{Target: "memo content"})
	if err != nil {
		return err
	}
	restoreText := sanitized.Text
	if aging.Digest(strings.TrimSpace(restoreText)) != aging.Digest(strings.TrimSpace(originalText)) {
		return &Error{"AIOS_MEMO_DIGEST_MISMATCH", "restored event SHA-256 does not match original"}
	}
	refs := append([]string{}, store.Refs(original["refs"])...)
	refs = append(refs, "source:restore", "restoredFromCompaction:"+compactionID)
	record, err := c.s.Append(c.ctx, map[string]any{
		"storage":      storage,
		"space":        eventString(original["space"]),
		"text":         restoreText,
		"refs":         refs,
		"scope":        eventString(original["scope"]),
		"agent":        eventString(original["agent"]),
		"supersedes":   []string{compactionID},
		"source":       "restore",
		"trustChannel": "cli",
	})
	if err != nil {
		return err
	}
	restoredText := eventString(record["text"])
	restoredDigest := aging.Digest(strings.TrimSpace(restoredText))
	if restoredDigest != aging.Digest(strings.TrimSpace(originalText)) {
		return &Error{"AIOS_MEMO_DIGEST_MISMATCH", "restored event SHA-256 does not match original"}
	}
	payload := map[string]any{
		"eventId":         eventString(record["eventId"]),
		"restoredEventId": eventString(original["eventId"]),
		"compactionEvent": compactionID,
		"sha256":          restoredDigest,
		"matchesOriginal": true,
	}
	if f.json {
		encoded, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(c.config.Output, string(encoded))
		return err
	}
	c.log(fmt.Sprintf("Restored %s from compaction %s (sha256=%s)", payload["restoredEventId"], compactionID, restoredDigest))
	return nil
}
