package entropy

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/lifecycle/govern/entropy/filesystem"
)

func stamp(now time.Time) string { return now.UTC().Format("20060102T150405") }

// Execute archives only selected dispatch artifacts. Archive and manifest failures
// are returned. Evidence failures remain observable in Report.Evidence, as in the oracle.
func Execute(ctx context.Context, config Config, raw Options) (Report, error) {
	options, err := Normalize(raw)
	if err != nil {
		return Report{}, err
	}
	if options.Mode == "off" {
		report, _ := selectArtifacts(config, options, nil, nil, 0)
		report.ScannedCount = nil
		report.Evidence = Evidence{Reason: "mode-off"}
		return report, nil
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if config.Workspace == "" || config.ContextDBRoot == "" {
		return Report{}, fmt.Errorf("entropy workspace and canonical ContextDB root required")
	}
	now := time.Now()
	if config.Now != nil {
		now = config.Now()
	}
	session := filepath.Join(config.ContextDBRoot, "sessions", options.SessionID)
	refs, err := recentReferences(filepath.Join(session, "l1-checkpoints.jsonl"))
	if err != nil {
		return Report{}, err
	}
	rows, err := listArtifacts(ctx, config, filepath.Join(session, "artifacts"))
	if err != nil {
		return Report{}, err
	}
	report, candidates := selectArtifacts(config, options, rows, refs, float64(now.UnixNano())/1e6)
	archiveRoot := filepath.Join(session, "archive", "entropy-gc-"+stamp(now))
	manifestPath := filepath.Join(archiveRoot, "manifest.json")
	if options.Mode == "auto" && len(candidates) > 0 {
		if err := os.MkdirAll(archiveRoot, 0755); err != nil {
			return report, err
		}
		for _, row := range candidates {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			target := filepath.Join(archiveRoot, row.name)
			if err := filesystem.Move(row.absolute, target); err != nil {
				return report, err
			}
			report.Archived = append(report.Archived, Archived{From: relative(config.Workspace, row.absolute), To: relative(config.Workspace, target), SizeBytes: row.size, MtimeMS: row.candidate(config.Workspace).MtimeMS})
			report.ArchivedCount = len(report.Archived)
		}
		report.ManifestPath = relative(config.Workspace, manifestPath)
		report.ArchiveRoot = relative(config.Workspace, archiveRoot)
		manifest := Manifest{SchemaVersion: 1, Kind: EventKind, SessionID: options.SessionID, CreatedAt: now.UTC().Format("2006-01-02T15:04:05.000Z"), Mode: options.Mode, Retain: options.Retain, MinAgeHours: options.MinAgeHours, ScannedCount: len(rows), CandidateCount: report.CandidateCount, ArchivedCount: report.ArchivedCount, Archived: report.Archived, Keep: report.Keep, SkippedReferenced: report.SkippedReferenced, SkippedFresh: report.SkippedFresh}
		raw, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return report, err
		}
		if err = os.WriteFile(manifestPath, append(raw, '\n'), 0644); err != nil {
			return report, err
		}
	}
	if options.PersistEvidence {
		report.Evidence = persist(ctx, config, report)
	}
	return report, nil
}
