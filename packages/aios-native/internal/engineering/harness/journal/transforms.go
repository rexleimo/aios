package journal

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func SourceControl(session p.Value, v p.Value, now time.Time) p.Value {
	stamp := now.UTC().Format("2006-01-02T15:04:05.000Z")
	stop := v.Get("stopRequested").Kind == p.BoolKind && v.Get("stopRequested").Bool
	requested := p.Null()
	if stop {
		requested = p.Str(sourceText(v.Get("requestedAt"), stamp))
	}
	return p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("kind", p.Str("solo-harness.control")), p.Field("sessionId", p.Str(sourceText(session, ""))), p.Field("stopRequested", p.Bool(stop)), p.Field("reason", p.Str(sourceText(v.Get("reason"), ""))), p.Field("requestedAt", requested), p.Field("updatedAt", p.Str(sourceText(v.Get("updatedAt"), stamp))))
}
func IterationFilename(value p.Value, log bool) string {
	number := p.Num(sourceNumber(value, 1)).String()
	for len(number) < 4 {
		number = "0" + number
	}
	suffix := ".json"
	if log {
		suffix = ".log.jsonl"
	}
	return "iteration-" + number + suffix
}
func ReadJSON(file string) p.Value {
	raw, err := os.ReadFile(file)
	if err != nil {
		return p.Null()
	}
	value, err := p.Parse(raw)
	if err != nil {
		return p.Null()
	}
	return value
}

// Transform is a closed adapter for source pure journal exports.
func Transform(method string, args []p.Value, now time.Time) (p.Value, error) {
	arg := func(index int) p.Value {
		if index < len(args) {
			return args[index]
		}
		return p.Value{}
	}
	switch method {
	case "normalizeText":
		if text := sourceText(arg(0), ""); text != "" {
			return p.Str(text), nil
		}
		fallback := arg(1)
		if fallback.Kind == p.Missing {
			fallback = p.Str("")
		}
		return fallback, nil
	case "normalizeAbsolutePath":
		text := sourceText(arg(0), "")
		if text == "" {
			return p.Str(""), nil
		}
		absolute, err := filepath.Abs(text)
		return p.Str(absolute), err
	case "toPosixPath":
		text := ""
		if v := arg(0); v.Truthy() {
			text = v.String()
		}
		return p.Str(strings.ReplaceAll(text, "\\", "/")), nil
	case "formatRelativePath":
		return p.Str(RelativePath(sourceText(arg(0), ""), sourceText(arg(1), ""))), nil
	case "normalizeStringArray":
		return sourceStrings(arg(0)), nil
	case "normalizeStage":
		return p.Str(sourceStage(arg(0), false)), nil
	case "normalizeOptionalStage":
		return p.Str(sourceStage(arg(0), true)), nil
	case "normalizeRunSummary":
		return SourceSummary(arg(0), now)
	case "normalizeIterationOutcome":
		return SourceIteration(arg(0), now)
	case "normalizePacingState":
		return SourcePacing(arg(0)), nil
	case "defaultWorktreeState":
		return SourceWorktree(arg(0)), nil
	case "defaultControl":
		return SourceControl(arg(0), arg(1), now), nil
	case "defaultBackoff":
		return fields(map[string]p.Value{"consecutiveInfraFailures": p.Num(0), "nextDelayMs": p.Num(0), "until": p.Null()}), nil
	case "iterationFileName", "iterationLogFileName":
		return p.Str(IterationFilename(arg(0), method == "iterationLogFileName")), nil
	case "renderObjectiveMarkdown":
		input := arg(0)
		labels := map[string]string{"objective": "(empty)", "provider": "(unknown)", "profile": "(unknown)"}
		resolved := map[string]string{}
		for key, fallback := range labels {
			v := input.Get(key)
			resolved[key] = fallback
			if v.Truthy() {
				resolved[key] = sourceText(v, fallback)
			}
		}
		return p.Str(fmt.Sprintf("# Solo Harness Objective\n\n- Objective: %s\n- Provider: %s\n- Profile: %s\n", resolved["objective"], resolved["provider"], resolved["profile"])), nil
	default:
		return p.Value{}, fmt.Errorf("unsupported journal transform: %s", method)
	}
}
