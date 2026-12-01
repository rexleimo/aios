package entropy

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

func Summary(report Report) string {
	if report.Mode == "off" {
		return fmt.Sprintf("Entropy GC skipped for %s: mode=off", report.SessionID)
	}
	if report.Mode == "dry-run" {
		return fmt.Sprintf("Entropy GC dry-run for %s: candidates=%d retain=%d minAgeHours=%d", report.SessionID, report.CandidateCount, report.Retain, report.MinAgeHours)
	}
	return fmt.Sprintf("Entropy GC auto for %s: archived=%d candidates=%d retain=%d minAgeHours=%d", report.SessionID, report.ArchivedCount, report.CandidateCount, report.Retain, report.MinAgeHours)
}
func NextActions(report Report) []string {
	if report.Mode == "off" {
		return []string{"Entropy GC skipped by mode=off"}
	}
	if report.Mode == "dry-run" {
		if report.CandidateCount > 0 {
			return []string{"Review dry-run candidates", "Run entropy-gc auto when safe"}
		}
		return []string{"No stale artifacts found"}
	}
	if report.ArchivedCount > 0 {
		return []string{"Review archive manifest", "Re-run learn-eval to confirm cleaner signal"}
	}
	return []string{"No stale artifacts required archiving"}
}
func EvidenceText(report Report, eventID string) string {
	parts := []string{fmt.Sprintf("mode=%s", report.Mode), fmt.Sprintf("candidates=%d", report.CandidateCount), fmt.Sprintf("archived=%d", report.ArchivedCount)}
	if eventID != "" {
		parts = append([]string{"event=" + eventID}, parts...)
	}
	if report.ManifestPath != "" {
		parts = append(parts, "manifest="+report.ManifestPath)
	}
	return strings.Join(parts, "; ")
}
func FailureCategory(message string) string {
	value := strings.ToLower(message)
	for _, needle := range []string{"permission", "eacces", "eperm"} {
		if strings.Contains(value, needle) {
			return "entropy-gc-permission"
		}
	}
	return "entropy-gc-error"
}

var unsafeTurn = regexp.MustCompile(`[^a-zA-Z0-9._:-]`)

func persist(ctx context.Context, config Config, report Report) Evidence {
	fail := func(err error) Evidence {
		category := FailureCategory(err.Error())
		if os.IsPermission(err) {
			category = "entropy-gc-permission"
		}
		return Evidence{Error: err.Error(), FailureCategory: category}
	}
	if config.Evidence == nil {
		return fail(fmt.Errorf("canonical entropy evidence writer unavailable"))
	}
	now := time.Now()
	if config.Now != nil {
		now = config.Now()
	}
	id := unsafeTurn.ReplaceAllString(strings.TrimSpace(report.SessionID), "")
	if id == "" {
		id = "session"
	}
	refs := []string{}
	if report.ManifestPath != "" {
		refs = append(refs, report.ManifestPath)
	}
	seq, err := config.Evidence.AppendEvent(ctx, Event{SessionID: report.SessionID, Role: "assistant", Kind: EventKind, Text: Summary(report), TurnID: "entropy:" + id + ":" + stamp(now), Refs: refs, NextStateRefs: refs})
	if err != nil {
		return fail(err)
	}
	eventID := fmt.Sprintf("%s#%d", report.SessionID, seq)
	checkpoint, err := config.Evidence.WriteCheckpoint(ctx, Checkpoint{SessionID: report.SessionID, Summary: Summary(report), Status: "running", VerificationResult: "partial", VerificationEvidence: EvidenceText(report, eventID), NextActions: NextActions(report), Artifacts: refs})
	if err != nil {
		return fail(err)
	}
	return Evidence{Persisted: true, EventID: eventID, CheckpointID: fmt.Sprintf("%s#C%d", report.SessionID, checkpoint), CheckpointStatus: "running"}
}
