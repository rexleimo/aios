package facts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func factNumber(value any) float64 {
	switch n := value.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		parsed, _ := n.Float64()
		return parsed
	}
	return 0
}

func factText(value any) string {
	text, _ := value.(string)
	return text
}

var failureCountPattern = regexp.MustCompile(`(?:after |consecutiveFailures=)(\d+)`)

func cadenceAbort(raw json.RawMessage, workspace string) (map[string]any, bool, error) {
	var value struct {
		SessionDir string `json:"sessionDir"`
	}
	if err := text16.Unmarshal(raw, &value); err != nil {
		return nil, false, err
	}
	if strings.TrimSpace(value.SessionDir) == "" {
		return nil, false, nil
	}
	relative, err := filepath.Rel(workspace, value.SessionDir)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return nil, false, errors.New("cadence journal directory escapes owned workspace")
	}
	summaryRaw, err := os.ReadFile(filepath.Join(value.SessionDir, "artifacts", "worker-journal", "run-summary.json"))
	if err != nil {
		return nil, false, err
	}
	var summary map[string]any
	if err = text16.Unmarshal(summaryRaw, &summary); err != nil {
		return nil, false, err
	}
	journalDir := filepath.Join(value.SessionDir, "artifacts", "worker-journal")
	files, err := filepath.Glob(filepath.Join(journalDir, "iteration-*.json"))
	if err != nil {
		return nil, false, err
	}
	sort.Strings(files)
	type ledgerRecord struct {
		Outcome      string   `json:"outcome"`
		FailureClass string   `json:"failureClass"`
		Summary      string   `json:"summary"`
		Evidence     []string `json:"evidence"`
		ShouldStop   bool     `json:"shouldStop"`
	}
	records := []ledgerRecord{}
	for _, file := range files {
		rawRecord, err := os.ReadFile(file)
		if err != nil {
			return nil, false, err
		}
		var record ledgerRecord
		if err = text16.Unmarshal(rawRecord, &record); err != nil {
			return nil, false, err
		}
		records = append(records, record)
	}
	// Recompute the retry backoff from the actual ledger with the canonical
	// scheduler instead of trusting the summary the abort turn overwrote. The
	// abort record replaces the fifth retry record, so its evidence supplies the
	// consecutive-failure count that the overwritten record no longer carries.
	retries := 0
	for _, record := range records {
		if record.Outcome != "infra-retry" || !scheduling.Retryable(record.FailureClass) {
			break
		}
		retries++
	}
	var latest ledgerRecord
	if len(records) > 0 {
		latest = records[len(records)-1]
	}
	reported := retries
	for _, line := range append([]string{latest.Summary}, latest.Evidence...) {
		for _, match := range failureCountPattern.FindAllStringSubmatch(line, -1) {
			if n, err := strconv.Atoi(match[1]); err == nil && n > reported {
				reported = n
			}
		}
	}
	backoff := scheduling.Backoff{}
	for n := 0; n < reported; n++ {
		backoff = scheduling.NextBackoff(backoff, scheduling.Iteration{Outcome: "infra-retry", FailureClass: "runtime-error"}, time.Now())
	}
	aborted := latest.Outcome == "failed" && latest.ShouldStop && strings.Contains(latest.Summary, "Aborted")
	outcome := factText(summary["lastOutcome"])
	failureClass := factText(summary["lastFailureClass"])
	if reported > 0 {
		return map[string]any{
			"nextDelayMs":           backoff.Delay,
			"abort":                 aborted,
			"persistedOutcome":      outcome,
			"persistedFailureClass": failureClass,
			"consecutiveFailures":   float64(reported),
			"actualBackoffState":    backoff,
			"actualBackoffHistory":  retries,
		}, true, nil
	}
	return map[string]any{"nextDelayMs": 0, "abort": aborted, "persistedOutcome": outcome, "persistedFailureClass": failureClass}, true, nil
}

func Pacing(op string, raw json.RawMessage, workspace string) (map[string]any, error) {
	if op == "quota" {
		var value fixtures.QuotaResult
		if err := text16.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		return map[string]any{"materialSlots": value.Quota.Used, "usedSlots": value.Quota.Used, "reasonCode": value.Decision.Reason, "actualChargedSpend": value.Charged, "actualQuotaState": value.Quota}, nil
	}
	if fields, ok, err := cadenceAbort(raw, workspace); err != nil {
		return nil, err
	} else if ok {
		return fields, nil
	}
	var value fixtures.CadenceResult
	if err := text16.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return map[string]any{"cadenceClass": value.Cadence.Class, "untilMs": value.Cadence.Until, "nextDelayMs": value.Backoff.Delay, "actualBackoffHistory": value.History, "abortObservation": "requires actual lifecycle.Run abort path; scheduling result alone grants no abort claim"}, nil
}
