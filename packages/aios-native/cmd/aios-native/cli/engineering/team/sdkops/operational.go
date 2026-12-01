package sdkops

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/history"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/hud"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func operationalSDK(ctx context.Context, op string, raw json.RawMessage) (any, bool, error) {
	switch op {
	case "team-watch-cadence", "team-watch-next-interval", "team-watch-meta", "team-watch-stall":
		value, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		switch op {
		case "team-watch-cadence":
			fallback := 1000.0
			if v := value.Get("fallbackMs"); v.Kind == j.Number {
				fallback = v.Num
			}
			return status.Cadence(value.Get("value"), fallback), true, nil
		case "team-watch-next-interval":
			return status.NextInterval(value.Get("current"), value.Get("options")), true, nil
		case "team-watch-meta":
			now := time.Now()
			if at, err := time.Parse(time.RFC3339Nano, value.Get("now").Text); err == nil {
				now = at
			}
			return status.WatchMeta(value.Get("state"), value.Get("options"), now), true, nil
		default:
			threshold := status.StalledThreshold(value.Get("thresholdMs"))
			tracker := status.StallTracker{Threshold: threshold}
			signals := j.Arr()
			for _, row := range value.Get("observations").Items {
				signals.Items = append(signals.Items, tracker.Observe(row.Get("state"), row.Get("nowMs").Num))
			}
			return j.Obj(j.Field("thresholdMs", j.Num(threshold)), j.Field("signals", signals)), true, nil
		}
	case "team-hud-render":
		value, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		return hud.Render(value.Get("state"), value.Get("options")), true, nil
	case "team-history-summary", "team-history-line", "team-history-insights":
		value, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		if op == "team-history-summary" {
			return history.Summary(value.Get("records")), true, nil
		}
		if op == "team-history-insights" {
			return history.Insights(value.Get("dispatchInsights")), true, nil
		}
		out, err := history.Line(value.Get("record"))
		return out, true, err
	case "skill-candidates-template-export":
		value, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		exporter := reporting.CandidateExporter{Root: value.Get("rootDir").Text}
		if stamp := value.Get("now"); stamp.Kind == j.String {
			at, err := time.Parse(time.RFC3339Nano, stamp.Text)
			if err != nil {
				return nil, true, err
			}
			exporter.Now = func() time.Time { return at }
		}
		out, err := exporter.Export(ctx, value.Get("state"), value.Get("options"))
		return out, true, err
	case "skill-candidates-filter", "skill-candidates-details", "skill-candidates-template", "skill-candidate-artifact":
		value, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		state, options := value.Get("state"), value.Get("options")
		switch op {
		case "skill-candidates-filter":
			return reporting.CandidateFilter(state, j.Coalesce(options.Get("draftId"), j.Str("")).JSString()), true, nil
		case "skill-candidates-details":
			return reporting.CandidateDetails(state, options), true, nil
		case "skill-candidates-template":
			return reporting.CandidateTemplate(state, options), true, nil
		default:
			out, err := reporting.CandidateArtifact(value.Get("rootDir").Text, value.Get("absPath").Text, value.Get("artifact"))
			return out, true, err
		}
	default:
		return nil, false, nil
	}
}
