package projection

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"strings"
	"time"
)

func CapabilityGuard(manifest, options j.Value, env map[string]string, now time.Time) j.Value {
	if text(options.Get("executionMode")) != "live" || options.Get("force").Truthy() {
		return j.Value{Kind: j.Null}
	}
	for _, key := range []string{"AIOS_ALLOW_UNKNOWN_CAPABILITIES", "AIOS_ALLOW_UNKNOWN_LIVE_CAPABILITIES"} {
		switch strings.ToLower(strings.TrimSpace(env[key])) {
		case "1", "true", "yes", "on":
			return j.Value{Kind: j.Null}
		}
	}
	keys := []string{}
	for _, key := range []string{"network", "browser", "sideEffect"} {
		if manifest.Get("summary").Get(key).Text == "unknown" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return j.Value{Kind: j.Null}
	}
	executors := j.Arr()
	for _, entry := range manifest.Get("executors").Items {
		unknown := []string{}
		for _, key := range []string{"network", "browser", "sideEffect"} {
			if entry.Get("capabilities").Get(key).Text == "unknown" {
				unknown = append(unknown, key)
			}
		}
		if id := text(entry.Get("id")); id != "" && len(unknown) > 0 {
			executors.Items = append(executors.Items, object("id", id, "jobCount", count(entry.Get("jobCount")), "unknown", unknown))
		}
	}
	quote := func(value j.Value) string { raw, _ := j.Stringify(value, 0); return string(raw) }
	preview := func(mode string, force bool) string {
		args := []string{"aios orchestrate", text(options.Get("blueprint")), "--task", quote(options.Get("taskTitle"))}
		if value := text(options.Get("contextSummary")); value != "" {
			args = append(args, "--context", quote(j.Str(value)))
		}
		session, resume := text(options.Get("sessionId")), text(options.Get("resumeSessionId"))
		if session != "" {
			args = append(args, "--session", session)
			if n := numeric(options.Get("limit")); n != 10 {
				args = append(args, "--limit", j.Num(n).JSString())
			}
		}
		if resume != "" && resume != session {
			args = append(args, "--resume", resume)
		}
		if value := text(options.Get("recommendationId")); value != "" {
			args = append(args, "--recommendation", value)
		}
		if options.Get("retryBlocked").Truthy() {
			args = append(args, "--retry-blocked")
		}
		if force {
			args = append(args, "--force")
		}
		if value := text(options.Get("dispatchMode")); value != "none" && value != "" {
			args = append(args, "--dispatch", value)
		}
		args = append(args, "--execute", mode)
		if value := text(options.Get("preflightMode")); value != "none" && value != "" {
			args = append(args, "--preflight", value)
		}
		return strings.Join(append(args, "--format", "json"), " ")
	}
	session := options.Get("sessionId")
	if !session.Truthy() {
		session = j.Value{Kind: j.Null}
	}
	return object("schemaVersion", 1, "generatedAt", stamp(now), "kind", "guardrail.capability-unknown", "sessionId", session, "executionMode", "live", "runtimeId", "subagent-runtime", "summary", manifest.Get("summary"), "unknownCapabilities", keys, "unknownExecutors", executors, "message", "[guard] refusing live execution: capability manifest has unknown surfaces ("+strings.Join(keys, ", ")+"). Run dry-run first, then override with --force (or AIOS_ALLOW_UNKNOWN_CAPABILITIES=1) when you accept the risk.", "suggestedCommands", []string{preview("dry-run", false), preview("live", true)})
}

func CapabilityWarning(guard j.Value) string {
	keys := []string{}
	for _, key := range guard.Get("unknownCapabilities").Items {
		keys = append(keys, key.JSString())
	}
	executors := []string{}
	for _, entry := range guard.Get("unknownExecutors").Items {
		unknown := []string{}
		for _, key := range entry.Get("unknown").Items {
			unknown = append(unknown, key.JSString())
		}
		executors = append(executors, text(entry.Get("id"))+"(jobs="+entry.Get("jobCount").JSString()+" unknown="+strings.Join(unknown, "/")+")")
	}
	label := strings.Join(executors, "; ")
	if label == "" {
		label = "(none)"
	}
	commands := []string{}
	for _, command := range guard.Get("suggestedCommands").Items {
		commands = append(commands, command.JSString())
	}
	return "[guard] refusing live execution: capability manifest has unknown surfaces (" + strings.Join(keys, ", ") + ").\nExecutors: " + label + "\nRun dry-run first, then override with --force (or AIOS_ALLOW_UNKNOWN_CAPABILITIES=1) when you accept the risk.\nSuggested:\n- " + strings.Join(commands, "\n- ")
}
