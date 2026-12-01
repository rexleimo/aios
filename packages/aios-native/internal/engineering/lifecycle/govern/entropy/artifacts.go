package entropy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var artifactName = regexp.MustCompile(`(?i)^dispatch-run-.*\.json$`)

type artifact struct {
	absolute string
	name     string
	mtime    float64
	size     int64
}

func relative(root, file string) string {
	value, _ := filepath.Rel(root, file)
	return filepath.ToSlash(value)
}
func (a artifact) candidate(root string) Candidate {
	return Candidate{Path: relative(root, a.absolute), SizeBytes: a.size, MtimeMS: int64(math.Floor(a.mtime))}
}

func recentReferences(file string) (map[string]bool, error) {
	refs := map[string]bool{}
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return refs, nil
	}
	if err != nil {
		return nil, err
	}
	checkpoints := []json.RawMessage{}
	for index, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !json.Valid([]byte(line)) {
			return nil, fmt.Errorf("checkpoint JSONL line %d: invalid JSON", index+1)
		}
		checkpoints = append(checkpoints, json.RawMessage(line))
	}
	start := len(checkpoints) - 20
	if start < 0 {
		start = 0
	}
	for _, raw := range checkpoints[start:] {
		var checkpoint struct {
			Artifacts []json.RawMessage `json:"artifacts"`
		}
		// The oracle ignores non-object checkpoints and non-array artifact fields.
		if json.Unmarshal(raw, &checkpoint) != nil {
			continue
		}
		for _, value := range checkpoint.Artifacts {
			var ref string
			if json.Unmarshal(value, &ref) != nil {
				continue
			}
			ref = filepath.ToSlash(ref)
			if artifactName.MatchString(filepath.Base(ref)) {
				refs[ref] = true
			}
		}
	}
	return refs, nil
}

func listArtifacts(ctx context.Context, config Config, directory string) ([]artifact, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return []artifact{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows := []artifact{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.Type().IsRegular() || !artifactName.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		rows = append(rows, artifact{absolute: filepath.Join(directory, entry.Name()), name: entry.Name(), mtime: float64(info.ModTime().UnixNano()) / 1e6, size: info.Size()})
	}
	if len(rows) > 1 && config.Compare == nil {
		return nil, fmt.Errorf("entropy locale comparison binding unavailable")
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].mtime != rows[j].mtime {
			return rows[i].mtime > rows[j].mtime
		}
		return config.Compare(rows[i].name, rows[j].name) < 0
	})
	return rows, nil
}

func selectArtifacts(config Config, options Options, rows []artifact, refs map[string]bool, nowMS float64) (Report, []artifact) {
	report := Report{OK: true, SessionID: options.SessionID, Mode: options.Mode, Retain: options.Retain, MinAgeHours: options.MinAgeHours, Candidates: []Candidate{}, Archived: []Archived{}, Keep: []string{}, SkippedReferenced: []Candidate{}, SkippedFresh: []Candidate{}, Evidence: Evidence{Reason: "not-requested"}}
	count := len(rows)
	report.ScannedCount = &count
	keep := options.Retain
	if keep > len(rows) {
		keep = len(rows)
	}
	for _, row := range rows[:keep] {
		report.Keep = append(report.Keep, relative(config.Workspace, row.absolute))
	}
	candidates := []artifact{}
	cutoff := nowMS - float64(options.MinAgeHours)*3600000
	for _, row := range rows[keep:] {
		candidate := row.candidate(config.Workspace)
		if refs[candidate.Path] {
			report.SkippedReferenced = append(report.SkippedReferenced, candidate)
		} else if row.mtime > cutoff {
			report.SkippedFresh = append(report.SkippedFresh, candidate)
		} else {
			report.Candidates = append(report.Candidates, candidate)
			candidates = append(candidates, row)
		}
	}
	report.CandidateCount = len(candidates)
	return report, candidates
}
