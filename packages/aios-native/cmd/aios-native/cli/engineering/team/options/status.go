package options

import (
	"fmt"
	"math"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func ParseStatus(args []string) (j.Value, bool, error) {
	options := j.Obj(j.Field("provider", j.Str("codex")), j.Field("sessionId", j.Str("")), j.Field("resumeSessionId", j.Str("")), j.Field("preset", j.Str("focused")), j.Field("watch", j.Bool(false)), j.Field("fast", j.Bool(false)), j.Field("showSkillCandidates", j.Bool(false)), j.Field("skillCandidateView", j.Str("inline")), j.Field("skillCandidateLimit", j.Num(0)), j.Field("exportSkillCandidatePatchTemplate", j.Bool(false)), j.Field("draftId", j.Str("")), j.Field("json", j.Bool(false)), j.Field("intervalMs", j.Num(1000)), j.Field("watchdog", j.Bool(false)))
	stringsFlags := map[string]string{"--provider": "provider", "--session": "sessionId", "--resume": "resumeSessionId", "--preset": "preset", "--skill-candidate-view": "skillCandidateView", "--draft-id": "draftId", "--skill-candidate-limit": "skillCandidateLimit", "--interval-ms": "intervalMs"}
	flags := map[string]string{"-w": "watch", "--watch": "watch", "--fast": "fast", "--no-fast": "fast", "--export-skill-candidate-patch-template": "exportSkillCandidatePatchTemplate", "--json": "json", "--watchdog": "watchdog"}
	raw := map[string]string{}
	values := map[string]bool{}
	positionals := []string{}
	help := false
	show := ""
	showSet := false
	for n := 0; n < len(args); n++ {
		token, value, explicit := args[n], "", false
		if at := strings.IndexByte(token, '='); at >= 0 {
			token, value, explicit = token[:at], token[at+1:], true
		}
		if token == "-h" || token == "--help" {
			help = true
			continue
		}
		if field, ok := flags[token]; ok {
			values[field] = token != "--no-fast"
			continue
		}
		if token == "--show-skill-candidates" {
			showSet = true
			if explicit {
				show = value
			} else if n+1 < len(args) && !strings.HasPrefix(args[n+1], "-") {
				n++
				show = args[n]
			}
			continue
		}
		if field, ok := stringsFlags[token]; ok {
			if !explicit {
				if n+1 >= len(args) {
					return options, true, nil
				}
				n++
				value = args[n]
			}
			raw[field] = value
			continue
		}
		if !strings.HasPrefix(token, "-") {
			positionals = append(positionals, args[n])
		}
	}
	if len(positionals) > 0 {
		options.Set("sessionId", j.Str(text16.TrimSpace(positionals[0])))
	}
	for _, field := range []string{"provider", "sessionId", "resumeSessionId"} {
		if value := raw[field]; value != "" {
			value = text16.TrimSpace(value)
			if field == "provider" {
				value = text16.RootLower(value)
				options.Set("providerExplicit", j.Bool(true))
			}
			options.Set(field, j.Str(value))
		}
	}
	presetExplicit := raw["preset"] != ""
	if presetExplicit {
		preset := text16.RootLower(text16.TrimSpace(raw["preset"]))
		if preset != "minimal" && preset != "focused" && preset != "full" {
			return options, false, fmt.Errorf("--preset must be one of: minimal, focused, full")
		}
		options.Set("preset", j.Str(preset))
	}
	for key, value := range values {
		options.Set(key, j.Bool(value))
	}
	if interval := raw["intervalMs"]; interval != "" {
		value := text16.RootLower(text16.TrimSpace(interval))
		if value == "auto" {
			options.Set("intervalMs", j.Str("auto"))
		} else {
			parsed := operations.DecimalPrefix(value)
			if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
				return options, false, fmt.Errorf("--interval-ms must be a positive integer or \"auto\"")
			}
			options.Set("intervalMs", j.Num(parsed))
		}
	}
	if showSet {
		options.Set("showSkillCandidates", j.Bool(true))
		view := text16.RootLower(text16.TrimSpace(show))
		if view == "inline" || view == "detail" || view == "list" {
			if view == "list" {
				view = "detail"
			}
			options.Set("skillCandidateView", j.Str(view))
		}
	}
	if view := raw["skillCandidateView"]; view != "" {
		view = text16.RootLower(text16.TrimSpace(view))
		if view != "inline" && view != "detail" && view != "list" {
			return options, false, fmt.Errorf("--skill-candidate-view must be one of: inline, detail")
		}
		if view == "list" {
			view = "detail"
		}
		options.Set("skillCandidateView", j.Str(view))
		options.Set("showSkillCandidates", j.Bool(true))
	}
	if values["exportSkillCandidatePatchTemplate"] {
		options.Set("showSkillCandidates", j.Bool(true))
	}
	if draft := raw["draftId"]; draft != "" {
		options.Set("draftId", j.Str(text16.TrimSpace(draft)))
		options.Set("showSkillCandidates", j.Bool(true))
	}
	if limit := raw["skillCandidateLimit"]; limit != "" {
		parsed := operations.DecimalPrefix(limit)
		if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
			return options, false, fmt.Errorf("--skill-candidate-limit must be a positive integer")
		}
		options.Set("skillCandidateLimit", j.Num(parsed))
		options.Set("showSkillCandidates", j.Bool(true))
	}
	if options.Get("sessionId").Text == "" {
		options.Set("sessionId", options.Get("resumeSessionId"))
	}
	if values["watch"] && !presetExplicit {
		options.Set("preset", j.Str("minimal"))
	}
	_, fastExplicit := values["fast"]
	interval := options.Get("intervalMs")
	eligible := interval.Kind == j.String && interval.Text == "auto" || interval.Kind == j.Number && interval.Num <= 500
	if !fastExplicit && values["watch"] && options.Get("preset").Text == "minimal" && eligible {
		options.Set("fast", j.Bool(true))
	}
	return options, help, nil
}
