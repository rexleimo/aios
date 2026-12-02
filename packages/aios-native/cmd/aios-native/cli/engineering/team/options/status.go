package options

import (
	"fmt"
	"math"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func ParseStatus(args []string) (p.Value, bool, error) {
	options := p.Obj(p.Field("provider", p.Str("codex")), p.Field("sessionId", p.Str("")), p.Field("resumeSessionId", p.Str("")), p.Field("preset", p.Str("focused")), p.Field("watch", p.Bool(false)), p.Field("fast", p.Bool(false)), p.Field("showSkillCandidates", p.Bool(false)), p.Field("skillCandidateView", p.Str("inline")), p.Field("skillCandidateLimit", p.Num(0)), p.Field("exportSkillCandidatePatchTemplate", p.Bool(false)), p.Field("draftId", p.Str("")), p.Field("json", p.Bool(false)), p.Field("intervalMs", p.Num(1000)), p.Field("watchdog", p.Bool(false)))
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
			if explicit {
				return options, false, fmt.Errorf("option %s does not take a value", token)
			}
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
		if strings.HasPrefix(token, "-") {
			return options, false, fmt.Errorf("unknown option: %s", args[n])
		}
		positionals = append(positionals, args[n])
	}
	if len(positionals) > 0 {
		options.Set("sessionId", p.Str(strings.TrimSpace(positionals[0])))
	}
	for _, field := range []string{"provider", "sessionId", "resumeSessionId"} {
		if value := raw[field]; value != "" {
			value = strings.TrimSpace(value)
			if field == "provider" {
				value = strings.ToLower(value)
				options.Set("providerExplicit", p.Bool(true))
			}
			options.Set(field, p.Str(value))
		}
	}
	presetExplicit := raw["preset"] != ""
	if presetExplicit {
		preset := strings.ToLower(strings.TrimSpace(raw["preset"]))
		if preset != "minimal" && preset != "focused" && preset != "full" {
			return options, false, fmt.Errorf("--preset must be one of: minimal, focused, full")
		}
		options.Set("preset", p.Str(preset))
	}
	for key, value := range values {
		options.Set(key, p.Bool(value))
	}
	if interval := raw["intervalMs"]; interval != "" {
		value := strings.ToLower(strings.TrimSpace(interval))
		if value == "auto" {
			options.Set("intervalMs", p.Str("auto"))
		} else {
			parsed := operations.DecimalPrefix(value)
			if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
				return options, false, fmt.Errorf("--interval-ms must be a positive integer or \"auto\"")
			}
			options.Set("intervalMs", p.Num(parsed))
		}
	}
	if showSet {
		options.Set("showSkillCandidates", p.Bool(true))
		view := strings.ToLower(strings.TrimSpace(show))
		if view == "inline" || view == "detail" || view == "list" {
			if view == "list" {
				view = "detail"
			}
			options.Set("skillCandidateView", p.Str(view))
		}
	}
	if view := raw["skillCandidateView"]; view != "" {
		view = strings.ToLower(strings.TrimSpace(view))
		if view != "inline" && view != "detail" && view != "list" {
			return options, false, fmt.Errorf("--skill-candidate-view must be one of: inline, detail")
		}
		if view == "list" {
			view = "detail"
		}
		options.Set("skillCandidateView", p.Str(view))
		options.Set("showSkillCandidates", p.Bool(true))
	}
	if values["exportSkillCandidatePatchTemplate"] {
		options.Set("showSkillCandidates", p.Bool(true))
	}
	if draft := raw["draftId"]; draft != "" {
		options.Set("draftId", p.Str(strings.TrimSpace(draft)))
		options.Set("showSkillCandidates", p.Bool(true))
	}
	if limit := raw["skillCandidateLimit"]; limit != "" {
		parsed := operations.DecimalPrefix(limit)
		if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
			return options, false, fmt.Errorf("--skill-candidate-limit must be a positive integer")
		}
		options.Set("skillCandidateLimit", p.Num(parsed))
		options.Set("showSkillCandidates", p.Bool(true))
	}
	if options.Get("sessionId").Text == "" {
		options.Set("sessionId", options.Get("resumeSessionId"))
	}
	if values["watch"] && !presetExplicit {
		options.Set("preset", p.Str("minimal"))
	}
	_, fastExplicit := values["fast"]
	interval := options.Get("intervalMs")
	eligible := interval.Kind == p.StringKind && interval.Text == "auto" || interval.Kind == p.NumberKind && interval.Num <= 500
	if !fastExplicit && values["watch"] && options.Get("preset").Text == "minimal" && eligible {
		options.Set("fast", p.Bool(true))
	}
	return options, help, nil
}
