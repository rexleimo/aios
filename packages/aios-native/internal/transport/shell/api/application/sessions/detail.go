package sessions

import (
	"os"
	"path/filepath"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Read projects the existing ContextDB files. Tail selection uses physical
// nonblank lines before parsing, so a damaged row still contributes to totals.
// A nil tail selects the source default; zero keeps the whole event stream.
func (s Store) Read(id string, tail *int) (j.Value, error) {
	directory, err := s.directory(id)
	if err != nil {
		return j.Value{}, err
	}
	if _, err = os.Stat(directory); err != nil {
		if os.IsNotExist(err) {
			return j.Value{}, &Error{404, "no such session: " + id}
		}
		return j.Value{}, err
	}
	limit := 120
	if tail != nil {
		limit = *tail
	}
	meta := readJSON(filepath.Join(directory, "meta.json"))
	checkpoints, checkpointTotal := readLines(filepath.Join(directory, "l1-checkpoints.jsonl"))
	events, eventTotal := eventLines(filepath.Join(directory, "l2-events.jsonl"), limit)
	projectedCheckpoints := []j.Value{}
	for _, row := range checkpoints {
		projectedCheckpoints = append(projectedCheckpoints, j.Obj(
			j.Field("seq", nullable(row.Get("seq"))), j.Field("ts", nullable(row.Get("ts"))),
			j.Field("status", nullable(row.Get("status"))), j.Field("summary", j.Str(slice(nullish(row.Get("summary"), ""), 400))),
			j.Field("nextActions", boundedStrings(row.Get("nextActions")))))
	}
	projectedEvents := []j.Value{}
	for _, row := range events {
		projectedEvents = append(projectedEvents, j.Obj(
			j.Field("seq", nullable(row.Get("seq"))), j.Field("ts", nullable(row.Get("ts"))),
			j.Field("role", nullable(row.Get("role"))), j.Field("kind", nullable(row.Get("kind"))),
			j.Field("text", j.Str(slice(nullish(row.Get("text"), ""), 400))), j.Field("refs", boundedStrings(row.Get("refs")))))
	}
	return j.Obj(j.Field("sessionId", j.Str(nullish(meta.Get("sessionId"), id))), j.Field("meta", meta),
		j.Field("summary", j.Str(readText(filepath.Join(directory, "l0-summary.md")))),
		j.Field("checkpoints", j.Arr(projectedCheckpoints...)), j.Field("checkpointTotal", j.Num(float64(checkpointTotal))),
		j.Field("events", j.Arr(projectedEvents...)), j.Field("eventTotal", j.Num(float64(eventTotal))), j.Field("eventTail", j.Num(float64(limit)))), nil
}

func nullable(value j.Value) j.Value {
	if value.Nullish() {
		return j.Value{Kind: j.Null}
	}
	return value
}
func boundedStrings(value j.Value) j.Value {
	items := []j.Value{}
	if value.Kind == j.Array {
		for i, item := range value.Items {
			if i == 5 {
				break
			}
			items = append(items, j.Str(item.JSString()))
		}
	}
	return j.Arr(items...)
}
func eventLines(file string, tail int) ([]j.Value, int) {
	bytes, err := os.ReadFile(file)
	if err != nil {
		return []j.Value{}, 0
	}
	lines := []string{}
	for _, line := range strings.Split(text16.DecodeUTF8(bytes), "\n") {
		if j.Trim(line) != "" {
			lines = append(lines, line)
		}
	}
	total := len(lines)
	if tail > 0 && tail < len(lines) {
		lines = lines[len(lines)-tail:]
	} else if tail < 0 {
		if tail <= -len(lines) {
			lines = nil
		} else {
			lines = lines[-tail:]
		}
	}
	rows := []j.Value{}
	for _, line := range lines {
		if value, err := j.Parse([]byte(line)); err == nil {
			rows = append(rows, value)
		}
	}
	return rows, total
}
