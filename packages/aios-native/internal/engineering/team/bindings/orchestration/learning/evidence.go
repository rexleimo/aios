package learning

import (
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type evidence struct{ record, artifact j.Value }

func artifactPath(v j.Value) string {
	path := s(v)
	if regexp.MustCompile(`(?i)(?:^|/)artifacts/dispatch-run-.*\.json$`).MatchString(strings.ReplaceAll(path, "\\", "/")) {
		return path
	}
	return ""
}
func evidenceToken(v j.Value, key string) string {
	match := regexp.MustCompile(key + `=([^;]+)`).FindStringSubmatch(j.First(v, j.Str("")).JSString())
	if len(match) < 2 {
		return ""
	}
	return s(j.Str(match[1]))
}
func firstArtifact(values j.Value) string {
	if values.Kind != j.Array {
		return ""
	}
	for _, v := range values.Items {
		if found := artifactPath(v); found != "" {
			return found
		}
	}
	return ""
}

func collect(root, session string, checkpoints, events []j.Value) ([]evidence, error) {
	order := []string{}
	candidates := map[string]j.Value{}
	put := func(path string, v j.Value) {
		if _, ok := candidates[path]; !ok {
			order = append(order, path)
		}
		candidates[path] = v
	}
	for _, checkpoint := range checkpoints {
		path := firstArtifact(checkpoint.Get("artifacts"))
		if path == "" {
			path = artifactPath(j.Str(evidenceToken(checkpoint.Get("telemetry").Get("verification").Get("evidence"), "artifact")))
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
		if event.Get("kind").Kind != j.String || event.Get("kind").Text != "orchestration.dispatch-run" {
			continue
		}
		path := firstArtifact(event.Get("refs"))
		if path == "" {
			continue
		}
		candidate := candidates[path]
		if candidate.Kind != j.Object {
			candidate = j.Obj()
		}
		candidate.Set("artifactPath", j.Str(path))
		candidate.Set("eventId", first(candidate.Get("eventId"), j.Str(session+"#"+event.Get("seq").JSString())))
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
		if executors.Kind != j.Array {
			executors = list()
		}
		seq := candidate.Get("checkpointSeq")
		if seq.Kind != j.Number || math.IsInf(seq.Num, 0) || math.IsNaN(seq.Num) {
			seq = value(nil)
		}
		timestamp := first(artifact.Get("persistedAt"), candidate.Get("eventTs"), candidate.Get("checkpointTs"), j.Str("")).JSString()
		row := object("artifactPath", path, "eventId", j.Coalesce(candidate.Get("eventId"), value(nil)), "checkpointSeq", seq, "ts", timestamp, "ok", truth(run.Get("ok")), "blockedJobs", blocked, "jobCount", len(jobs), "executors", executors, "finalOutputs", len(run.Get("finalOutputs").Items), "workItems", workItems(artifact))
		rows = append(rows, evidence{record: row, artifact: artifact})
	}
	sort.SliceStable(rows, func(a, b int) bool {
		return compare(rows[b].record.Get("ts").JSString(), rows[a].record.Get("ts").JSString()) < 0
	})
	return rows, nil
}

func workItems(artifact j.Value) j.Value {
	items := artifact.Get("workItemTelemetry").Get("items").Items
	byType := map[string][2]float64{}
	typeOrder := []string{}
	failures, retries := map[string]float64{}, map[string]float64{}
	done, blocked := 0, 0
	for _, item := range items {
		kind := s(first(item.Get("itemType"), j.Str("unknown")))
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
			failure := s(first(item.Get("failureClass"), j.Str("none")))
			if failure != "" && failure != "none" {
				failures[failure]++
			}
		}
		if state == "done" {
			done++
		}
		byType[kind] = counts
		retry := s(first(item.Get("retryClass"), j.Str("none")))
		if retry != "" && retry != "none" {
			retries[retry]++
		}
	}
	types := []j.Value{}
	for _, kind := range typeOrder {
		counts := byType[kind]
		types = append(types, object("itemType", kind, "total", counts[0], "blocked", counts[1]))
	}
	return object("total", len(items), "blocked", blocked, "done", done, "byType", types, "failureCounts", sortedCounts(failures, "failureClass"), "retryCounts", sortedCounts(retries, "retryClass"))
}
