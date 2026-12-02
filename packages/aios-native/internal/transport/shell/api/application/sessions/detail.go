package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Read projects the existing ContextDB files. Tail selection uses physical
// nonblank lines before parsing, so a damaged row still contributes to totals.
// A nil tail selects the source default; zero keeps the whole event stream.
func (s Store) Read(id string, tail *int) (map[string]any, error) {
	directory, err := s.directory(id)
	if err != nil {
		return nil, err
	}
	if _, err = os.Stat(directory); err != nil {
		if os.IsNotExist(err) {
			return nil, &Error{404, "no such session: " + id}
		}
		return nil, err
	}
	limit := 120
	if tail != nil {
		limit = *tail
	}
	meta := readJSON(filepath.Join(directory, "meta.json"))
	checkpoints, checkpointTotal := readLines(filepath.Join(directory, "l1-checkpoints.jsonl"))
	events, eventTotal := eventLines(filepath.Join(directory, "l2-events.jsonl"), limit)
	projectedCheckpoints := []any{}
	for _, raw := range checkpoints {
		row, _ := raw.(map[string]any)
		projectedCheckpoints = append(projectedCheckpoints, map[string]any{
			"seq":         row["seq"],
			"ts":          row["ts"],
			"status":      row["status"],
			"summary":     slice(nullish(row["summary"], ""), 400),
			"nextActions": boundedStrings(row["nextActions"]),
		})
	}
	projectedEvents := []any{}
	for _, raw := range events {
		row, _ := raw.(map[string]any)
		projectedEvents = append(projectedEvents, map[string]any{
			"seq":  row["seq"],
			"ts":   row["ts"],
			"role": row["role"],
			"kind": row["kind"],
			"text": slice(nullish(row["text"], ""), 400),
			"refs": boundedStrings(row["refs"]),
		})
	}
	return map[string]any{
		"sessionId":       nullish(meta["sessionId"], id),
		"meta":            meta,
		"summary":         readText(filepath.Join(directory, "l0-summary.md")),
		"checkpoints":     projectedCheckpoints,
		"checkpointTotal": checkpointTotal,
		"events":          projectedEvents,
		"eventTotal":      eventTotal,
		"eventTail":       limit,
	}, nil
}

func boundedStrings(value any) []string {
	items := []string{}
	if arr, ok := value.([]any); ok {
		for i, item := range arr {
			if i == 5 {
				break
			}
			items = append(items, stringify(item))
		}
	}
	return items
}

func eventLines(file string, tail int) ([]any, int) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return []any{}, 0
	}
	lines := []string{}
	for _, line := range strings.Split(decodeUTF8(raw), "\n") {
		if strings.TrimSpace(line) != "" {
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
	rows := []any{}
	for _, line := range lines {
		var value any
		if err := json.Unmarshal([]byte(line), &value); err == nil {
			rows = append(rows, value)
		}
	}
	return rows, total
}
