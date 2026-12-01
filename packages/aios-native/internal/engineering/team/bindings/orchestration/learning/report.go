package learning

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Registry is a read-only canonical Execution registry view. Learning never
// maintains client aliases or a second provider/profile catalogue.
type Registry interface {
	FromRuntime(context.Context, string) (provider string, teamSupported bool, err error)
}

func Build(ctx context.Context, data *store.Store, session string, limit int, now time.Time, registry Registry) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	if data == nil {
		return j.Value{}, errors.New("canonical ContextDB session paths required")
	}
	paths := data.SessionPaths(session)
	metaRaw, err := os.ReadFile(paths.Meta)
	if err != nil {
		return j.Value{}, err
	}
	meta, err := j.Parse([]byte(text16.DecodeUTF8(metaRaw)))
	if err != nil {
		return j.Value{}, err
	}
	if meta.Nullish() {
		return j.Value{}, fmt.Errorf("Cannot read properties of null (reading 'sessionId')")
	}
	checkpoints, err := strictRecords(paths.Checkpoints, false)
	if err != nil {
		return j.Value{}, err
	}
	events, err := strictRecords(paths.Events, true)
	if err != nil {
		return j.Value{}, err
	}
	if limit <= 0 {
		limit = 10
	}
	selected := checkpoints[max(0, len(checkpoints)-limit):]
	dispatch, err := collect(data.WorkspaceRoot, session, selected, events)
	if err != nil {
		return j.Value{}, err
	}
	provider, teamProvider := "", false
	runtime := strings.ToLower(s(first(meta.Get("agent"), meta.Get("session").Get("agent"))))
	if registry != nil {
		provider, teamProvider, err = registry.FromRuntime(ctx, runtime)
		if err != nil {
			return j.Value{}, err
		}
	} else if turn.Member(runtime, turn.RuntimeIDs) {
		return j.Value{}, errors.New("canonical Execution runtime/provider registry view unavailable")
	}
	hindsight, err := buildHindsight(meta, dispatch, provider, teamProvider, now)
	if err != nil {
		return j.Value{}, err
	}
	statuses := object("running", 0, "blocked", 0, "done", 0)
	verification := object("unknown", 0, "passed", 0, "failed", 0, "partial", 0)
	failures := map[string]float64{}
	cost := object("inputTokens", 0, "outputTokens", 0, "totalTokens", 0, "usd", 0)
	telemetryCount, known, retryTotal, retryMax, elapsedTotal, elapsedCount, elapsedMax := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0
	for _, checkpoint := range selected {
		if checkpoint.Nullish() {
			return j.Value{}, fmt.Errorf("Cannot read properties of null (reading 'status')")
		}
		state := checkpoint.Get("status")
		key := "running"
		if state.Kind == j.String && (state.Text == "running" || state.Text == "blocked" || state.Text == "done") {
			key = state.Text
		}
		increment(&statuses, key, 1)
		telemetry := checkpoint.Get("telemetry")
		result := telemetry.Get("verification").Get("result")
		resultKey := "unknown"
		if result.Kind == j.String && (result.Text == "unknown" || result.Text == "passed" || result.Text == "failed" || result.Text == "partial") {
			resultKey = result.Text
		}
		increment(&verification, resultKey, 1)
		if !telemetry.Truthy() {
			continue
		}
		telemetryCount++
		if resultKey != "unknown" {
			known++
		}
		retry := count(telemetry.Get("retryCount"))
		retryTotal += retry
		retryMax = max(retryMax, retry)
		if elapsed := telemetry.Get("elapsedMs"); elapsed.Kind == j.Number && number(elapsed) == elapsed.Num && elapsed.Num >= 0 {
			n := count(elapsed)
			elapsedTotal += n
			elapsedCount++
			elapsedMax = max(elapsedMax, n)
		}
		if failure := strings.ToLower(s(first(telemetry.Get("failureCategory")))); failure != "" {
			failures[failure]++
		}
		for _, field := range []string{"inputTokens", "outputTokens", "totalTokens"} {
			increment(&cost, field, count(telemetry.Get("cost").Get(field)))
		}
		increment(&cost, "usd", max(0, number(telemetry.Get("cost").Get("usd"))))
	}
	if number(cost.Get("totalTokens")) == 0 {
		cost.Set("totalTokens", j.Num(number(cost.Get("inputTokens"))+number(cost.Get("outputTokens"))))
	}
	cost.Set("usd", j.Num(rounded(number(cost.Get("usd")), 4)))
	executors, itemFailures, itemRetries := map[string]float64{}, map[string]float64{}, map[string]float64{}
	types := map[string][2]float64{}
	blockedJobs, totalItems, blockedItems, doneItems, successful, blockedRuns := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0
	for _, item := range dispatch {
		r := item.record
		blockedJobs += number(r.Get("blockedJobs"))
		if truth(r.Get("ok")) {
			successful++
		} else {
			blockedRuns++
		}
		for _, executor := range r.Get("executors").Items {
			executors[executor.JSString()]++
		}
		work := r.Get("workItems")
		totalItems += count(work.Get("total"))
		blockedItems += count(work.Get("blocked"))
		doneItems += count(work.Get("done"))
		for _, row := range work.Get("byType").Items {
			kind := s(row.Get("itemType"))
			if kind == "" {
				continue
			}
			n := types[kind]
			n[0] += count(row.Get("total"))
			n[1] += count(row.Get("blocked"))
			types[kind] = n
		}
		for _, row := range work.Get("failureCounts").Items {
			if kind := s(row.Get("failureClass")); kind != "" {
				itemFailures[kind] += count(row.Get("count"))
			}
		}
		for _, row := range work.Get("retryCounts").Items {
			if kind := s(row.Get("retryClass")); kind != "" {
				itemRetries[kind] += count(row.Get("count"))
			}
		}
	}
	byType := []j.Value{}
	for kind, n := range types {
		byType = append(byType, object("itemType", kind, "total", n[0], "blocked", n[1], "blockedRate", rounded(average(n[1], n[0]), 2)))
	}
	sort.SliceStable(byType, func(a, b int) bool {
		left, right := byType[a], byType[b]
		if number(left.Get("blockedRate")) != number(right.Get("blockedRate")) {
			return number(left.Get("blockedRate")) > number(right.Get("blockedRate"))
		}
		if number(left.Get("blocked")) != number(right.Get("blocked")) {
			return number(left.Get("blocked")) > number(right.Get("blocked"))
		}
		return compare(s(left.Get("itemType")), s(right.Get("itemType"))) < 0
	})
	latestArtifact, latestEvent := value(nil), value(nil)
	if len(dispatch) > 0 {
		latestArtifact = j.Coalesce(dispatch[0].record.Get("artifactPath"), value(nil))
		latestEvent = j.Coalesce(dispatch[0].record.Get("eventId"), value(nil))
	}
	sessionView := j.Obj()
	for _, key := range []string{"sessionId", "agent", "project", "goal", "updatedAt"} {
		sessionView.Set(key, meta.Get(key))
	}
	summary := object("session", sessionView, "sample", object("totalCheckpoints", len(checkpoints), "analyzedCheckpoints", len(selected), "telemetryCheckpoints", telemetryCount, "limit", limit), "status", object("counts", statuses), "signals", object(
		"verification", object("counts", verification, "knownCount", known, "passRate", rounded(number(verification.Get("passed"))/max(known, 1), 2), "unknownRate", rounded(number(verification.Get("unknown"))/max(float64(len(selected)), 1), 2)),
		"retry", object("total", retryTotal, "average", rounded(average(retryTotal, telemetryCount), 2), "max", retryMax), "elapsed", object("average", rounded(average(elapsedTotal, elapsedCount), 0), "max", elapsedMax), "failures", object("top", sortedCounts(failures, "category")), "cost", cost,
		"dispatch", object("runs", len(dispatch), "successfulRuns", successful, "blockedRuns", blockedRuns, "blockedJobs", blockedJobs, "hindsight", hindsight, "executorUsage", sortedCounts(executors, "executor"), "workItems", object("total", totalItems, "blocked", blockedItems, "done", doneItems, "blockedRate", rounded(average(blockedItems, totalItems), 2), "byType", byType, "failureClasses", sortedCounts(itemFailures, "failureClass"), "retryClasses", sortedCounts(itemRetries, "retryClass")), "latestArtifactPath", latestArtifact, "latestEventId", latestEvent)))
	summary.Set("recommendations", recommendations(summary))
	return summary, nil
}
