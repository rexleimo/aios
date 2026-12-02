package projection

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"time"
)

var capabilityKeys = []string{"read", "write", "network", "browser", "sideEffect"}

func capabilitySet(level string) p.Value {
	out := p.Obj()
	for _, key := range capabilityKeys {
		out.Set(key, p.Str(level))
	}
	return out
}
func stamp(now time.Time) string { return now.UTC().Format("2006-01-02T15:04:05.000Z") }

func Capabilities(dispatch p.Value, mode, runtime string, now time.Time) p.Value {
	if dispatch.Nullish() {
		return p.Null()
	}
	entries := dispatch.Get("executorDetails").Items
	if len(entries) == 0 {
		for _, raw := range dispatch.Get("executorRegistry").Items {
			entries = append(entries, object("id", text(raw), "label", text(raw)))
		}
	}
	rows := p.Arr()
	summary := capabilitySet("no")
	for _, entry := range entries {
		id := text(entry.Get("id"))
		if id == "" {
			continue
		}
		count := 0
		editable := false
		for _, job := range dispatch.Get("jobs").Items {
			if text(job.Get("launchSpec").Get("executor")) == id {
				count++
				editable = editable || (job.Get("launchSpec").Get("canEditFiles").Kind == p.BoolKind && job.Get("launchSpec").Get("canEditFiles").Bool)
			}
		}
		caps := capabilitySet("no")
		notes := []string{}
		if count > 0 {
			switch id {
			case "local-merge-gate":
				caps.Set("read", p.Str("yes"))
			case "local-phase", "local-control":
				caps.Set("read", p.Str("yes"))
				if mode == "live" {
					caps.Set("network", p.Str("unknown"))
					caps.Set("browser", p.Str("unknown"))
					caps.Set("sideEffect", p.Str("unknown"))
					if editable {
						caps.Set("write", p.Str("yes"))
						caps.Set("sideEffect", p.Str("yes"))
					}
				}
			default:
				if mode != "none" {
					caps = capabilitySet("unknown")
				}
			}
		}
		if mode == "live" && (id == "local-phase" || id == "local-control") {
			notes = append(notes, "Live mode delegates phase execution to subagent-runtime; network/browser access depends on client tooling and prompt constraints.")
		}
		modes := []string{}
		for _, raw := range entry.Get("executionModes").Items {
			if value := text(raw); value != "" {
				modes = append(modes, value)
			}
		}
		if len(modes) > 0 && mode != "none" && !has(modes, mode) {
			notes = append(notes, "Declared executionModes="+join(modes, ",")+" differ from requested mode="+mode+".")
		}
		if mode == "dry-run" {
			notes = append(notes, "Dry-run mode is simulation-only and does not mutate workspace files.")
		}
		label := text(entry.Get("label"))
		if label == "" {
			label = id
		}
		rows.Items = append(rows.Items, object("id", id, "label", label, "jobCount", count, "capabilities", caps, "notes", notes))
		for _, key := range capabilityKeys {
			old, next := summary.Get(key).Text, caps.Get(key).Text
			if old != "yes" && (next == "yes" || next == "unknown") {
				summary.Set(key, p.Str(next))
			}
		}
	}
	return object("schemaVersion", 1, "generatedAt", stamp(now), "executionMode", mode, "runtimeId", runtime, "summary", summary, "executors", rows)
}
