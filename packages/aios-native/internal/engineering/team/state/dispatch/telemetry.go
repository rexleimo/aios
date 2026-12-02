package dispatch

import (
	"strings"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func telemetryStatus(raw p.Value) (string, error) {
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
func WithArtifact(telemetry p.Value, artifact string, now time.Time) (p.Value, error) {
	if telemetry.Nullish() || telemetry.Kind != p.ObjectKind && telemetry.Kind != p.ArrayKind {
		return p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("generatedAt", p.Str(now.UTC().Format("2006-01-02T15:04:05.000Z"))), p.Field("totals", p.Obj(p.Field("total", p.Num(0)), p.Field("queued", p.Num(0)), p.Field("running", p.Num(0)), p.Field("blocked", p.Num(0)), p.Field("done", p.Num(0)))), p.Field("items", p.Arr())), nil
	}
	items := p.Arr()
	totals := map[string]int{"total": 0, "queued": 0, "running": 0, "blocked": 0, "done": 0}
	for _, item := range array(telemetry.Get("items")) {
		status, err := telemetryStatus(item.Get("status"))
		if err != nil {
			return p.Value{}, err
		}
		totals["total"]++
		totals[status]++
		item = spread(item)
		if artifact != "" {
			// Source keeps duplicate existing artifact refs; only the appended ref is unique.
			refs := p.Arr()
			has := false
			for _, raw := range array(item.Get("artifactRefs")) {
				ref, err := normalized(raw)
				if err != nil {
					return p.Value{}, err
				}
				if ref != "" {
					refs.Items = append(refs.Items, p.Str(ref))
					has = has || ref == artifact
				}
			}
			if !has {
				refs.Items = append(refs.Items, p.Str(artifact))
			}
			item.Set("artifactRefs", refs)
		}
		items.Items = append(items.Items, item)
	}
	summary := p.Obj()
	for _, name := range []string{"total", "queued", "running", "blocked", "done"} {
		summary.Set(name, p.Num(float64(totals[name])))
	}
	telemetry = spread(telemetry)
	telemetry.Set("totals", summary)
	telemetry.Set("items", items)
	return telemetry, nil
}
