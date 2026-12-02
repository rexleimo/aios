package learning

import (
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type evidence struct{ record, artifact p.Value }

func artifactPath(v p.Value) string {
	path := s(v)
	if regexp.MustCompile(`(?i)(?:^|/)artifacts/dispatch-run-.*\.json$`).MatchString(strings.ReplaceAll(path, "\\", "/")) {
		return path
	}
	return ""
}
func evidenceToken(v p.Value, key string) string {
	match := regexp.MustCompile(key + `=([^;]+)`).FindStringSubmatch(p.First(v, p.Str("")).String())
	if len(match) < 2 {
		return ""
	}
	return s(p.Str(match[1]))
}
func firstArtifact(values p.Value) string {
	if values.Kind != p.ArrayKind {
		return ""
	}
	for _, v := range values.Items {
		if found := artifactPath(v); found != "" {
			return found
		}
	}
	return ""
}

func collect(root, session string, checkpoints, events []p.Value) ([]evidence, error) {
	order := []string{}
	candidates := map[string]p.Value{}
	put := func(path string, v p.Value) {
		if _, ok := candidates[path]; !ok {
			order = append(order, path)
		}
		candidates[path] = v
	}
	for _, checkpoint := range checkpoints {
		path := firstArtifact(checkpoint.Get("artifacts"))
		if path == "" {
			path = artifactPath(p.Str(evidenceToken(checkpoint.Get("telemetry").Get("verification").Get("evidence"), "artifact")))
		}
		if path == "" {
			continue
		}
		id := evidenceToken(checkpoint.Get("telemetry").Get("verification").Get("evidence"), "event")
		var eventID any
		if id != "" {
			eventID = id
		}
		put(path, object("artifactPath", path, "checkpointSeq", checkpoint.Get("seq"), "checkpointTs", checkpoint.Get("ts"), "eventId", eventID))
	}
	for _, event := range events {
		if event.Get("kind").Kind != p.StringKind || event.Get("kind").Text != "orchestration.dispatch-run" {
			continue
		}
		path := firstArtifact(event.Get("refs"))
		if path == "" {
			continue
		}
		candidate := candidates[path]
		if candidate.Kind != p.ObjectKind {
			candidate = p.Obj()
		}
		candidate.Set("artifactPath", p.Str(path))
		candidate.Set("eventId", first(candidate.Get("eventId"), p.Str(session+"#"+event.Get("seq").String())))
		candidate.Set("eventTs", event.Get("ts"))
		candidate.Set("eventText", event.Get("text"))
		put(path, candidate)
	}
	rows := []evidence{}
	for _, path := range order {
		candidate := candidates[path]
		artifact, err := readOptional(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return nil, err
		}
		run := artifact.Get("dispatchRun")
		jobs := run.Get("jobRuns").Items
		blocked := 0
		for _, job := range jobs {
			if job.Get("status").Text == "blocked" {
				blocked++
			}
		}
		executors := run.Get("executorRegistry")
		if executors.Kind != p.ArrayKind {
			executors = list()
		}
		seq := candidate.Get("checkpointSeq")
		if seq.Kind != p.NumberKind || math.IsInf(seq.Num, 0) || math.IsNaN(seq.Num) {
			seq = value(nil)
		}
		timestamp := first(artifact.Get("persistedAt"), candidate.Get("eventTs"), candidate.Get("checkpointTs"), p.Str("")).String()
		row := object("artifactPath", path, "eventId", p.Coalesce(candidate.Get("eventId"), value(nil)), "checkpointSeq", seq, "ts", timestamp, "ok", truth(run.Get("ok")), "blockedJobs", blocked, "jobCount", len(jobs), "executors", executors, "finalOutputs", len(run.Get("finalOutputs").Items), "workItems", workItems(artifact))
		rows = append(rows, evidence{record: row, artifact: artifact})
	}
	sort.SliceStable(rows, func(a, b int) bool {
		return compare(rows[b].record.Get("ts").String(), rows[a].record.Get("ts").String()) < 0
	})
	return rows, nil
}

func workItems(artifact p.Value) p.Value {
	items := artifact.Get("workItemTelemetry").Get("items").Items
	byType := map[string][2]float64{}
	typeOrder := []string{}
	failures, retries := map[string]float64{}, map[string]float64{}
	done, blocked := 0, 0
	for _, item := range items {
		kind := s(first(item.Get("itemType"), p.Str("unknown")))
		if kind == "" {
			kind = "unknown"
		}
		counts, ok := byType[kind]
		if !ok {
			typeOrder = append(typeOrder, kind)
		}
		counts[0]++
		state := status(item.Get("status"))
		if state == "blocked" {
			counts[1]++
			blocked++
			failure := s(first(item.Get("failureClass"), p.Str("none")))
			if failure != "" && failure != "none" {
				failures[failure]++
			}
		}
		if state == "done" {
			done++
		}
		byType[kind] = counts
		retry := s(first(item.Get("retryClass"), p.Str("none")))
		if retry != "" && retry != "none" {
			retries[retry]++
		}
	}
	types := []p.Value{}
	for _, kind := range typeOrder {
		counts := byType[kind]
		types = append(types, object("itemType", kind, "total", counts[0], "blocked", counts[1]))
	}
	return object("total", len(items), "blocked", blocked, "done", done, "byType", types, "failureCounts", sortedCounts(failures, "failureClass"), "retryCounts", sortedCounts(retries, "retryClass"))
}
