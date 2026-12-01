package dispatch

import (
	"strings"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func telemetryStatus(raw j.Value) (string, error) {
	s, err := normalized(raw)
	if err != nil {
		return "", err
	}
	s = strings.ToLower(s)
	switch s {
	case "completed", "simulated", "done":
		return "done", nil
	case "running":
		return "running", nil
	case "blocked", "needs-input":
		return "blocked", nil
	default:
		return "queued", nil
	}
}
func WithArtifact(telemetry j.Value, artifact string, now time.Time) (j.Value, error) {
	if telemetry.Nullish() || telemetry.Kind != j.Object && telemetry.Kind != j.Array {
		return j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("generatedAt", j.Str(now.UTC().Format("2006-01-02T15:04:05.000Z"))), j.Field("totals", j.Obj(j.Field("total", j.Num(0)), j.Field("queued", j.Num(0)), j.Field("running", j.Num(0)), j.Field("blocked", j.Num(0)), j.Field("done", j.Num(0)))), j.Field("items", j.Arr())), nil
	}
	items := j.Arr()
	totals := map[string]int{"total": 0, "queued": 0, "running": 0, "blocked": 0, "done": 0}
	for _, item := range array(telemetry.Get("items")) {
		status, err := telemetryStatus(item.Get("status"))
		if err != nil {
			return j.Value{}, err
		}
		totals["total"]++
		totals[status]++
		item = spread(item)
		if artifact != "" {
			// Source keeps duplicate existing artifact refs; only the appended ref is unique.
			refs := j.Arr()
			has := false
			for _, raw := range array(item.Get("artifactRefs")) {
				ref, err := normalized(raw)
				if err != nil {
					return j.Value{}, err
				}
				if ref != "" {
					refs.Items = append(refs.Items, j.Str(ref))
					has = has || ref == artifact
				}
			}
			if !has {
				refs.Items = append(refs.Items, j.Str(artifact))
			}
			item.Set("artifactRefs", refs)
		}
		items.Items = append(items.Items, item)
	}
	summary := j.Obj()
	for _, name := range []string{"total", "queued", "running", "blocked", "done"} {
		summary.Set(name, j.Num(float64(totals[name])))
	}
	telemetry = spread(telemetry)
	telemetry.Set("totals", summary)
	telemetry.Set("items", items)
	return telemetry, nil
}
