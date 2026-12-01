package hygiene

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd"
)

type options struct {
	json                 bool
	archiveStaleSessions bool
	rotateEvents         bool
	minAgeDays           int
	maxEvents            int
}

type ArchivedSession struct {
	SessionID string `json:"sessionId"`
	From      string `json:"from"`
	To        string `json:"to"`
}

type ArchiveResult struct {
	Moved   []ArchivedSession `json:"moved"`
	Skipped int               `json:"skipped"`
}

type RotatedLog struct {
	File         string `json:"file"`
	ArchiveFile  string `json:"archiveFile"`
	MovedLines   int    `json:"movedLines"`
	KeptLines    int    `json:"keptLines"`
	BytesBefore  int    `json:"bytesBefore"`
	BytesAfter   int    `json:"bytesAfter"`
	SHA256Before string `json:"sha256Before"`
	SHA256After  string `json:"sha256After"`
}

type RotateResult struct {
	Rotated   []RotatedLog `json:"rotated"`
	Untouched int          `json:"untouched"`
}

func parseFlags(rest []string) (options, error) {
	opts := options{minAgeDays: DefaultMinAgeDays, maxEvents: DefaultMaxEvents}
	usageMsg := "Usage: memo hygiene [--json] [--min-age-days N] [--archive-stale-sessions] [--rotate-events] [--max-events N]"
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		nextVal := func() (string, error) {
			if i+1 >= len(rest) {
				return "", subcmd.Usage(arg + " requires a value\n" + usageMsg)
			}
			i++
			return rest[i], nil
		}
		switch {
		case arg == "--json":
			opts.json = true
		case arg == "--archive-stale-sessions":
			opts.archiveStaleSessions = true
		case arg == "--rotate-events":
			opts.rotateEvents = true
		case arg == "--min-age-days":
			raw, err := nextVal()
			if err != nil {
				return opts, err
			}
			n, err := subcmd.ParsePositiveInt(raw, "--min-age-days")
			if err != nil {
				return opts, err
			}
			opts.minAgeDays = n
		case strings.HasPrefix(arg, "--min-age-days="):
			n, err := subcmd.ParsePositiveInt(strings.TrimPrefix(arg, "--min-age-days="), "--min-age-days")
			if err != nil {
				return opts, err
			}
			opts.minAgeDays = n
		case arg == "--max-events":
			raw, err := nextVal()
			if err != nil {
				return opts, err
			}
			n, err := subcmd.ParsePositiveInt(raw, "--max-events")
			if err != nil {
				return opts, err
			}
			opts.maxEvents = n
		case strings.HasPrefix(arg, "--max-events="):
			n, err := subcmd.ParsePositiveInt(strings.TrimPrefix(arg, "--max-events="), "--max-events")
			if err != nil {
				return opts, err
			}
			opts.maxEvents = n
		default:
			return opts, subcmd.Usage(usageMsg)
		}
	}
	return opts, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func archiveStaleSessions(c *subcmd.Context, report SurveyReport) (ArchiveResult, error) {
	dbRoot := c.Store.ContextRoot(false)
	sessionsDir := filepath.Join(dbRoot, "sessions")
	archiveDir := filepath.Join(dbRoot, "archive", "sessions")
	res := ArchiveResult{Moved: []ArchivedSession{}}
	for _, s := range report.Sessions {
		if !s.Archivable {
			res.Skipped++
			continue
		}
		from := filepath.Join(sessionsDir, s.SessionID)
		to := filepath.Join(archiveDir, s.SessionID)
		if _, err := os.Stat(to); err == nil {
			return res, &subcmd.Error{
				Code:    "AIOS_MEMO_HYGIENE_CONFLICT",
				Message: "hygiene archive target already exists; resolve it manually: " + to,
			}
		}
		if err := os.MkdirAll(archiveDir, 0755); err != nil {
			return res, err
		}
		if err := os.Rename(from, to); err != nil {
			return res, err
		}
		res.Moved = append(res.Moved, ArchivedSession{
			SessionID: s.SessionID,
			From:      toWorkspaceRelative(c.Store.WorkspaceRoot, from),
			To:        toWorkspaceRelative(c.Store.WorkspaceRoot, to),
		})
	}
	return res, nil
}

func rotateSessionEvents(c *subcmd.Context, maxEvents int, now time.Time) (RotateResult, error) {
	sessionsDir := filepath.Join(c.Store.ContextRoot(false), "sessions")
	names, err := listDirNames(sessionsDir)
	if err != nil {
		return RotateResult{}, err
	}
	stamp := now.UTC().Format("20060102T150405Z")
	res := RotateResult{Rotated: []RotatedLog{}}
	for _, id := range names {
		eventsPath := filepath.Join(sessionsDir, id, "l2-events.jsonl")
		raw, err := os.ReadFile(eventsPath)
		if os.IsNotExist(err) || len(raw) == 0 {
			res.Untouched++
			continue
		}
		if err != nil {
			return res, err
		}
		lines := strings.Split(string(raw), "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) <= maxEvents {
			res.Untouched++
			continue
		}
		movedLines := lines[:len(lines)-maxEvents]
		keptLines := lines[len(lines)-maxEvents:]
		archivePath := filepath.Join(filepath.Dir(eventsPath), "l2-events.archive-"+stamp+".jsonl")
		beforeHash := sha256Hex(raw)
		f, err := os.OpenFile(archivePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return res, err
		}
		_, writeErr := f.WriteString(strings.Join(movedLines, "\n") + "\n")
		closeErr := f.Close()
		if writeErr != nil {
			return res, writeErr
		}
		if closeErr != nil {
			return res, closeErr
		}
		after := []byte(strings.Join(keptLines, "\n") + "\n")
		if err := os.WriteFile(eventsPath, after, 0644); err != nil {
			return res, err
		}
		res.Rotated = append(res.Rotated, RotatedLog{
			File:         toWorkspaceRelative(c.Store.WorkspaceRoot, eventsPath),
			ArchiveFile:  toWorkspaceRelative(c.Store.WorkspaceRoot, archivePath),
			MovedLines:   len(movedLines),
			KeptLines:    len(keptLines),
			BytesBefore:  len(raw),
			BytesAfter:   len(after),
			SHA256Before: beforeHash,
			SHA256After:  sha256Hex(after),
		})
	}
	return res, nil
}

// Run executes `aios memo hygiene [options]`.
func Run(c *subcmd.Context, argv []string) error {
	opts, err := parseFlags(argv[1:])
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	report, err := Survey(c, opts.minAgeDays, now)
	if err != nil {
		return err
	}
	if !opts.archiveStaleSessions && !opts.rotateEvents {
		if opts.json {
			return c.PrintJSON(report)
		}
		c.Log(RenderReport(report))
		return nil
	}
	result := map[string]any{"generatedAt": report.GeneratedAt}
	var archived *ArchiveResult
	var rotated *RotateResult
	if opts.archiveStaleSessions {
		ar, err := archiveStaleSessions(c, report)
		if err != nil {
			return err
		}
		archived = &ar
		result["archive"] = ar
	}
	if opts.rotateEvents {
		rr, err := rotateSessionEvents(c, opts.maxEvents, now)
		if err != nil {
			return err
		}
		rotated = &rr
		result["rotate"] = rr
	}
	if opts.json {
		return c.PrintJSON(result)
	}
	archivedCount, rotatedCount := 0, 0
	if archived != nil {
		archivedCount = len(archived.Moved)
		for _, m := range archived.Moved {
			c.Log(fmt.Sprintf("archived: %s (%s -> %s)", m.SessionID, m.From, m.To))
		}
		c.Log(fmt.Sprintf("archived %d session(s), skipped %d", len(archived.Moved), archived.Skipped))
	}
	if rotated != nil {
		rotatedCount = len(rotated.Rotated)
		for _, r := range rotated.Rotated {
			c.Log(fmt.Sprintf("rotated: %s moved=%d kept=%d archive=%s sha256 %s -> %s",
				r.File, r.MovedLines, r.KeptLines, r.ArchiveFile, r.SHA256Before, r.SHA256After))
		}
		c.Log(fmt.Sprintf("rotated %d event log(s), %d at or below the keep threshold", len(rotated.Rotated), rotated.Untouched))
	}
	c.Log(fmt.Sprintf("hygiene applied: %d archived, %d rotated, 0 deleted", archivedCount, rotatedCount))
	return nil
}
