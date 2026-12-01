// Package options parses collaboration CLI options without executing operations.
package options

import (
	"fmt"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"strings"
)

func integerPrefix(raw string) int {
	n := operations.DecimalPrefix(raw)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	maximum := int(^uint(0) >> 1)
	if n >= float64(maximum) {
		return maximum
	}
	if n <= -float64(maximum) {
		return -maximum
	}
	return int(n)
}

func ParseHistory(args []string) (j.Value, bool, error) {
	options := j.Obj(j.Field("provider", j.Str("codex")), j.Field("limit", j.Num(10)), j.Field("concurrency", j.Num(4)), j.Field("fast", j.Bool(false)), j.Field("qualityFailedOnly", j.Bool(false)), j.Field("qualityCategory", j.Str("")), j.Field("qualityCategoryPrefix", j.Str("")), j.Field("qualityCategoryPrefixMode", j.Str("any")), j.Field("draftId", j.Str("")), j.Field("since", j.Str("")), j.Field("status", j.Str("")), j.Field("json", j.Bool(false)))
	fields := map[string]string{"--provider": "provider", "--limit": "limit", "--concurrency": "concurrency", "--quality-category": "qualityCategory", "--quality-category-prefix": "qualityCategoryPrefix", "--quality-category-prefix-mode": "qualityCategoryPrefixMode", "--draft-id": "draftId", "--since": "since", "--status": "status"}
	flags := map[string]string{"--fast": "fast", "--quality-failed-only": "qualityFailedOnly", "--json": "json"}
	help := false
	for n := 0; n < len(args); n++ {
		token, value, explicit := args[n], "", false
		if at := strings.IndexByte(token, '='); at >= 0 {
			token, value, explicit = token[:at], token[at+1:], true
		}
		if token == "--help" || token == "-h" {
			help = true
			continue
		}
		if field, ok := flags[token]; ok {
			options.Set(field, j.Bool(true))
			continue
		}
		field, ok := fields[token]
		if !ok {
			continue
		}
		if !explicit {
			if n+1 >= len(args) {
				return options, true, nil
			}
			n++
			value = args[n]
		}
		if value == "" {
			continue
		}
		normalized := text16.TrimSpace(value)
		switch field {
		case "provider":
			options.Set(field, j.Str(text16.RootLower(normalized)))
			options.Set("providerExplicit", j.Bool(true))
		case "limit", "concurrency":
			parsed := operations.DecimalPrefix(value)
			if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
				return options, false, fmt.Errorf("%s must be a positive integer", token)
			}
			options.Set(field, j.Num(parsed))
		case "qualityCategoryPrefixMode":
			normalized = text16.RootLower(normalized)
			if normalized != "any" && normalized != "all" {
				return options, false, fmt.Errorf("--quality-category-prefix-mode must be one of: any, all")
			}
			options.Set(field, j.Str(normalized))
		case "since":
			if normalized != "" {
				at, ok := dates.Parse(normalized)
				if !ok {
					return options, true, nil
				}
				normalized = at.UTC().Format("2006-01-02T15:04:05.000Z")
			}
			options.Set(field, j.Str(normalized))
		default:
			options.Set(field, j.Str(normalized))
		}
	}
	return options, help, nil
}

func ParseCandidates(args []string) (j.Value, bool, error) {
	options := j.Obj(j.Field("action", j.Str("export")), j.Field("provider", j.Str("codex")), j.Field("sessionId", j.Str("")), j.Field("resumeSessionId", j.Str("")), j.Field("skillCandidateLimit", j.Num(0)), j.Field("draftId", j.Str("")), j.Field("outputPath", j.Str("")), j.Field("json", j.Bool(false)))
	fields := map[string]string{"--provider": "provider", "--session": "sessionId", "--resume": "resumeSessionId", "--draft-id": "draftId", "--output": "outputPath"}
	help := false
	action := false
	for n := 0; n < len(args); n++ {
		token, value, explicit := args[n], "", false
		if at := strings.IndexByte(token, '='); at >= 0 {
			token, value, explicit = token[:at], token[at+1:], true
		}
		if field, ok := fields[token]; ok || token == "--skill-candidate-limit" {
			if !explicit {
				if n+1 >= len(args) {
					return options, true, nil
				}
				n++
				value = args[n]
			}
			if token == "--skill-candidate-limit" {
				number := operations.DecimalPrefix(value)
				if math.IsNaN(number) || math.IsInf(number, 0) || number <= 0 {
					return options, false, fmt.Errorf("--skill-candidate-limit must be a positive integer")
				}
				options.Set("skillCandidateLimit", j.Num(number))
			} else {
				if field == "provider" {
					if value != "" {
						options.Set(field, j.Str(text16.RootLower(text16.TrimSpace(value))))
						options.Set("providerExplicit", j.Bool(true))
					}
				} else {
					options.Set(field, j.Str(text16.TrimSpace(value)))
				}
			}
			continue
		}
		switch token {
		case "-h", "--help":
			help = true
		case "--json":
			options.Set("json", j.Bool(true))
		default:
			if !action && !strings.HasPrefix(token, "-") {
				name := strings.ToLower(text16.TrimSpace(args[n]))
				if name != "list" && name != "export" {
					return options, false, fmt.Errorf("team skill-candidates action must be one of: list, export")
				}
				options.Set("action", j.Str(name))
				action = true
			}
		}
	}
	if options.Get("sessionId").Text == "" {
		options.Set("sessionId", options.Get("resumeSessionId"))
	}
	if options.Get("action").Text != "export" && options.Get("outputPath").Text != "" {
		return options, false, fmt.Errorf("--output is only supported by team skill-candidates export")
	}
	return options, help, nil
}
func Parse(command string, args []string) (domain.Options, bool, error) {
	o := domain.Options{}
	help := false
	live := false
	positionals := []string{}
	stringsFlags := map[string]*string{"--task": &o.Task, "--context": &o.Context, "--blueprint": &o.Blueprint, "--session": &o.Session, "--resume": &o.Resume, "--client": &o.Client, "--plan": &o.PlanPath, "--format": &o.Format, "--execute": &o.Mode, "--dispatch": &o.Dispatch, "--preflight": &o.Preflight, "--context-task": &o.ContextTask, "--recommendation": &o.Recommendation}
	for n := 0; n < len(args); n++ {
		token := args[n]
		value := ""
		explicit := false
		if i := strings.IndexByte(token, '='); i >= 0 {
			value = token[i+1:]
			token = token[:i]
			explicit = true
		}
		if dst, ok := stringsFlags[token]; ok {
			if !explicit {
				if n+1 >= len(args) {
					return o, true, nil
				}
				n++
				value = args[n]
			}
			*dst = value
			continue
		}
		switch token {
		case "-h", "--help":
			help = true
		case "--dry-run":
			o.DryRun = true
		case "--live":
			live = true
		case "--json":
			o.JSON = true
		case "--serial":
			o.Serial = true
		case "--force":
			o.Force = true
		case "--retry-blocked":
			o.Retry = true
		case "--concurrency", "--workers", "--limit", "--context-budget":
			if !explicit {
				if n+1 >= len(args) {
					return o, true, nil
				}
				n++
				value = args[n]
			}
			parsed := integerPrefix(value)
			if parsed <= 0 {
				return o, false, fmt.Errorf("%s must be a positive integer", token)
			}
			switch token {
			case "--limit":
				o.Limit = parsed
			case "--context-budget":
				o.ContextBudget = parsed
			default:
				o.Concurrency = parsed
			}
		default: // Commander source tolerates unknown options and excess arguments.
			if command == "team" && strings.Contains(token, ":") && !strings.HasPrefix(token, "--") {
				parts := strings.SplitN(token, ":", 2)
				o.Concurrency = integerPrefix(parts[0])
				o.Client = parts[1]
				switch o.Client {
				case "codex":
					o.Client = "codex-cli"
				case "claude":
					o.Client = "claude-code"
				case "gemini":
					o.Client = "gemini-cli"
				case "pi":
					o.Client = "pi-coding-agent"
				}
			} else if !strings.HasPrefix(token, "-") {
				positionals = append(positionals, args[n])
			}
		}
	}
	if command == "orchestrate" && len(positionals) > 0 {
		o.Blueprint = positionals[0]
	}
	if command == "work" && o.Task == "" {
		o.Task = strings.Join(positionals, " ")
	}
	if o.Format == "" {
		o.Format = "text"
		if o.JSON {
			o.Format = "json"
		}
	}
	o.Format = strings.ToLower(text16.TrimSpace(o.Format))
	if command == "team" {
		if o.Concurrency <= 0 {
			o.Concurrency = 3
		}
		o.Dispatch = "local"
		o.Mode = "dry-run"
		if live {
			o.Mode = "live"
			o.DryRun = false
		} else if o.DryRun {
			o.Mode = "dry-run"
		}
	}
	if command == "orchestrate" && o.DryRun {
		o.Mode = "dry-run"
	}
	return o, help, nil
}
