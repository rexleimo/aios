// Package hygiene implements `aios memo hygiene` survey, session archival, and
// loss-accounted event log rotation without ever deleting data.
package hygiene

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

const (
	DefaultMinAgeDays = 7
	DefaultMaxEvents  = 500
)

type SessionInfo struct {
	SessionID   string   `json:"sessionId"`
	Status      string   `json:"status"`
	UpdatedAt   string   `json:"updatedAt"`
	AgeDays     *float64 `json:"ageDays"`
	SpaceLevel  bool     `json:"spaceLevel"`
	Stale       bool     `json:"stale"`
	Archivable  bool     `json:"archivable"`
	EventsBytes int      `json:"eventsBytes"`
	EventsLines int      `json:"eventsLines"`
}

type PinnedInfo struct {
	Source    string `json:"source"`
	Space     string `json:"space"`
	Chars     int    `json:"chars"`
	MaxChars  int    `json:"maxChars"`
	Remaining int    `json:"remaining"`
	Truncated bool   `json:"truncated"`
}

type EventRetention struct {
	File      string  `json:"file"`
	SessionID string  `json:"sessionId"`
	Bytes     int     `json:"bytes"`
	Lines     int     `json:"lines"`
	OldestTs  *string `json:"oldestTs"`
	NewestTs  *string `json:"newestTs"`
}

type SurveyReport struct {
	GeneratedAt     string           `json:"generatedAt"`
	MinAgeDays      int              `json:"minAgeDays"`
	Sessions        []SessionInfo    `json:"sessions"`
	Pinned          []PinnedInfo     `json:"pinned"`
	EventsRetention []EventRetention `json:"eventsRetention"`
	Proposals       []string         `json:"proposals"`
}

func listDirNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func toWorkspaceRelative(workspaceRoot, target string) string {
	rel, err := filepath.Rel(workspaceRoot, target)
	if err != nil {
		return filepath.ToSlash(target)
	}
	return filepath.ToSlash(rel)
}

func parseSessionMeta(dir string) map[string]any {
	raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return nil
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	return obj
}

func sessionAgeDays(meta map[string]any, now time.Time) *float64 {
	if meta == nil {
		return nil
	}
	raw, _ := meta["updatedAt"].(string)
	if subcmd.Trim(raw) == "" {
		raw, _ = meta["createdAt"].(string)
	}
	iso := store.NormalizeISO(raw)
	if iso == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, iso)
	if err != nil {
		return nil
	}
	days := math.Max(0, now.Sub(parsed).Hours()/24.0)
	return &days
}

func describeEventLog(eventsPath, sessionID, workspaceRoot string) (*EventRetention, error) {
	raw, err := os.ReadFile(eventsPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var oldest, newest *string
	for _, line := range lines {
		if subcmd.Trim(line) == "" {
			continue
		}
		var row map[string]any
		if json.Unmarshal([]byte(line), &row) != nil {
			continue
		}
		ts, _ := row["ts"].(string)
		if ts == "" {
			ts, _ = row["timestamp"].(string)
		}
		if store.NormalizeISO(ts) == "" {
			continue
		}
		if oldest == nil || ts < *oldest {
			v := ts
			oldest = &v
		}
		if newest == nil || ts > *newest {
			v := ts
			newest = &v
		}
	}
	return &EventRetention{
		File:      toWorkspaceRelative(workspaceRoot, eventsPath),
		SessionID: sessionID,
		Bytes:     len(raw),
		Lines:     len(lines),
		OldestTs:  oldest,
		NewestTs:  newest,
	}, nil
}

func pinnedSurveyEntry(source, space, content string) PinnedInfo {
	rendered := store.RenderPinned(content, subcmd.DefaultPinnedMaxChars)
	chars := store.LengthUTF16(store.NormalizePinnedContent(content))
	remaining := rendered.MaxChars - chars
	if remaining < 0 {
		remaining = 0
	}
	return PinnedInfo{
		Source:    source,
		Space:     space,
		Chars:     chars,
		MaxChars:  rendered.MaxChars,
		Remaining: remaining,
		Truncated: rendered.Truncated,
	}
}

func Survey(c *subcmd.Context, minAgeDays int, now time.Time) (SurveyReport, error) {
	dbRoot := c.Store.ContextRoot(false)
	sessionsDir := filepath.Join(dbRoot, "sessions")
	names, err := listDirNames(sessionsDir)
	if err != nil {
		return SurveyReport{}, err
	}
	sessions := []SessionInfo{}
	retention := []EventRetention{}
	for _, id := range names {
		dir := filepath.Join(sessionsDir, id)
		meta := parseSessionMeta(dir)
		status, updatedAt := "unknown", ""
		if meta != nil {
			if s, ok := meta["status"].(string); ok && subcmd.Trim(s) != "" {
				status = s
			}
			updatedAt, _ = meta["updatedAt"].(string)
		}
		age := sessionAgeDays(meta, now)
		spaceLevel := strings.HasPrefix(id, subcmd.SessionPrefix)
		stale := status == "running" && !spaceLevel && age != nil && *age >= float64(minAgeDays)
		logInfo, err := describeEventLog(filepath.Join(dir, "l2-events.jsonl"), id, c.Store.WorkspaceRoot)
		if err != nil {
			return SurveyReport{}, err
		}
		bytesCount, linesCount := 0, 0
		if logInfo != nil {
			bytesCount, linesCount = logInfo.Bytes, logInfo.Lines
			retention = append(retention, *logInfo)
		}
		sessions = append(sessions, SessionInfo{
			SessionID:   id,
			Status:      status,
			UpdatedAt:   updatedAt,
			AgeDays:     age,
			SpaceLevel:  spaceLevel,
			Stale:       stale,
			Archivable:  stale,
			EventsBytes: bytesCount,
			EventsLines: linesCount,
		})
	}
	sort.Slice(retention, func(i, j int) bool { return retention[i].File < retention[j].File })

	pinned := []PinnedInfo{}
	for _, backend := range []string{"split", "file"} {
		blocks, err := c.Store.ReadPinnedEntries(c.Ctx, backend)
		if err != nil {
			return SurveyReport{}, err
		}
		for _, block := range blocks {
			pinned = append(pinned, pinnedSurveyEntry("memo:"+backend+":"+block.SafeSpace, block.SafeSpace, block.Content))
		}
	}
	for _, id := range names {
		raw, err := os.ReadFile(filepath.Join(sessionsDir, id, "pinned.md"))
		if err != nil || len(raw) == 0 {
			continue
		}
		pinned = append(pinned, pinnedSurveyEntry("session:"+id, strings.TrimPrefix(id, subcmd.SessionPrefix), string(raw)))
	}

	proposals := []string{}
	for _, s := range sessions {
		if s.Archivable {
			proposals = append(proposals, fmt.Sprintf("archive stale session %s (running, age %s): memo hygiene --archive-stale-sessions", s.SessionID, formatAge(s.AgeDays)))
		}
	}
	for _, p := range pinned {
		if p.Truncated {
			proposals = append(proposals, fmt.Sprintf("pinned block over budget needs an explicit tidy: %s %d/%d chars — review, then rewrite with 'memo pin set'", p.Source, p.Chars, p.MaxChars))
		}
	}
	for _, r := range retention {
		if r.Lines > DefaultMaxEvents {
			proposals = append(proposals, fmt.Sprintf("event log above the keep threshold: %s (%d lines, %s): memo hygiene --rotate-events", r.File, r.Lines, formatBytes(r.Bytes)))
		}
	}
	return SurveyReport{
		GeneratedAt:     store.FormatISO(now),
		MinAgeDays:      minAgeDays,
		Sessions:        sessions,
		Pinned:          pinned,
		EventsRetention: retention,
		Proposals:       proposals,
	}, nil
}

func formatAge(age *float64) string {
	if age == nil || math.IsNaN(*age) || math.IsInf(*age, 0) {
		return "unknown"
	}
	return fmt.Sprintf("%dd", int(math.Round(*age)))
}

func formatBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d bytes", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024.0*1024.0))
}

func RenderReport(report SurveyReport) string {
	lines := []string{
		fmt.Sprintf("Hygiene survey (min-age %dd, generated %s)", report.MinAgeDays, report.GeneratedAt),
		"Sessions:",
	}
	if len(report.Sessions) == 0 {
		lines = append(lines, "  (none)")
	}
	for _, s := range report.Sessions {
		tag := "[ok]"
		if s.Archivable {
			tag = "[stale]"
		} else if s.Status == "unknown" {
			tag = "[unknown]"
		}
		suffix := ""
		if s.SpaceLevel {
			suffix = " space-level"
		}
		lines = append(lines, fmt.Sprintf("  %s %s status=%s age=%s events=%d lines/%s%s",
			tag, s.SessionID, s.Status, formatAge(s.AgeDays), s.EventsLines, formatBytes(s.EventsBytes), suffix))
	}
	lines = append(lines, "Pinned blocks:")
	if len(report.Pinned) == 0 {
		lines = append(lines, "  (none)")
	}
	for _, p := range report.Pinned {
		tag, trunc := "[ok]", ""
		if p.Truncated {
			tag, trunc = "[over-budget]", ", truncated"
		}
		lines = append(lines, fmt.Sprintf("  %s %s %d/%d chars, remaining %d%s", tag, p.Source, p.Chars, p.MaxChars, p.Remaining, trunc))
	}
	lines = append(lines, "Event retention (l2-events.jsonl):")
	if len(report.EventsRetention) == 0 {
		lines = append(lines, "  (none)")
	}
	for _, e := range report.EventsRetention {
		span := ""
		if e.OldestTs != nil && e.NewestTs != nil {
			span = ", " + *e.OldestTs + " -> " + *e.NewestTs
		}
		lines = append(lines, fmt.Sprintf("  %s: %d lines, %s%s", e.File, e.Lines, formatBytes(e.Bytes), span))
	}
	lines = append(lines, "Proposals (nothing was changed):")
	if len(report.Proposals) == 0 {
		lines = append(lines, "  (none)")
	}
	for _, prop := range report.Proposals {
		lines = append(lines, "  - "+prop)
	}
	return strings.Join(lines, "\n")
}
