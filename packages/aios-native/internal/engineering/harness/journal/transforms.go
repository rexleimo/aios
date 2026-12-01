package journal

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func SourceControl(session j.Value, v j.Value, now time.Time) j.Value {
	stamp := now.UTC().Format("2006-01-02T15:04:05.000Z")
	stop := v.Get("stopRequested").Kind == j.Boolean && v.Get("stopRequested").Bool
	requested := j.Value{Kind: j.Null}
	if stop {
		requested = j.Str(sourceText(v.Get("requestedAt"), stamp))
	}
	return j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("kind", j.Str("solo-harness.control")), j.Field("sessionId", j.Str(sourceText(session, ""))), j.Field("stopRequested", j.Bool(stop)), j.Field("reason", j.Str(sourceText(v.Get("reason"), ""))), j.Field("requestedAt", requested), j.Field("updatedAt", j.Str(sourceText(v.Get("updatedAt"), stamp))))
}
func IterationFilename(value j.Value, log bool) string {
	number := j.Num(sourceNumber(value, 1)).JSString()
	for len(number) < 4 {
		number = "0" + number
	}
	suffix := ".json"
	if log {
		suffix = ".log.jsonl"
	}
	return "iteration-" + number + suffix
}
func ReadJSON(file string) j.Value {
	raw, err := os.ReadFile(file)
	if err != nil {
		return j.Value{Kind: j.Null}
	}
	value, err := j.Parse(raw)
	if err != nil {
		return j.Value{Kind: j.Null}
	}
	return value
}

// Transform is a closed adapter for source pure journal exports.
func Transform(method string, args []j.Value, now time.Time) (j.Value, error) {
	arg := func(index int) j.Value {
		if index < len(args) {
			return args[index]
		}
		return j.Value{}
	}
	switch method {
	case "normalizeText":
		if text := sourceText(arg(0), ""); text != "" {
			return j.Str(text), nil
		}
		fallback := arg(1)
		if fallback.Kind == j.Undefined {
			fallback = j.Str("")
		}
		return fallback, nil
	case "normalizeAbsolutePath":
		text := sourceText(arg(0), "")
		if text == "" {
			return j.Str(""), nil
		}
		absolute, err := filepath.Abs(text)
		return j.Str(absolute), err
	case "toPosixPath":
		text := ""
		if v := arg(0); v.Truthy() {
			text = v.JSString()
		}
		return j.Str(strings.ReplaceAll(text, "\\", "/")), nil
	case "formatRelativePath":
		return j.Str(RelativePath(sourceText(arg(0), ""), sourceText(arg(1), ""))), nil
	case "normalizeStringArray":
		return sourceStrings(arg(0)), nil
	case "normalizeStage":
		return j.Str(sourceStage(arg(0), false)), nil
	case "normalizeOptionalStage":
		return j.Str(sourceStage(arg(0), true)), nil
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
		return fields(map[string]j.Value{"consecutiveInfraFailures": j.Num(0), "nextDelayMs": j.Num(0), "until": j.Value{Kind: j.Null}}), nil
	case "iterationFileName", "iterationLogFileName":
		return j.Str(IterationFilename(arg(0), method == "iterationLogFileName")), nil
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
		return j.Str(fmt.Sprintf("# Solo Harness Objective\n\n- Objective: %s\n- Provider: %s\n- Profile: %s\n", resolved["objective"], resolved["provider"], resolved["profile"])), nil
	default:
		return j.Value{}, fmt.Errorf("unsupported journal transform: %s", method)
	}
}
