package options

import (
	"fmt"
	"math"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// Registry validation stays with the canonical operations owner, as on the
// other Team CLI paths; this parser does not duplicate provider catalogue facts.
func ParseWatchdog(args []string) (p.Value, bool, error) {
	options := p.Obj(p.Field("provider", p.Str("codex")), p.Field("sessionId", p.Str("")), p.Field("resumeSessionId", p.Str("")), p.Field("workers", p.Num(2)), p.Field("json", p.Bool(false)))
	raw := map[string]string{}
	positionals := []string{}
	help := false
	for n := 0; n < len(args); n++ {
		token, value, explicit := args[n], "", false
		if at := strings.IndexByte(token, '='); at >= 0 {
			token, value, explicit = token[:at], token[at+1:], true
		}
		switch token {
		case "-h", "--help":
			help = true
		case "--json":
			if explicit {
				return options, false, fmt.Errorf("option %s does not take a value", token)
			}
			options.Set("json", p.Bool(true))
		case "--provider", "--session", "--resume", "--workers":
			if !explicit {
				if n+1 >= len(args) {
					return options, true, nil
				}
				n++
				value = args[n]
			}
			raw[token] = value
		default:
			if strings.HasPrefix(token, "-") {
				return options, false, fmt.Errorf("unknown option: %s", args[n])
			}
			positionals = append(positionals, args[n])
		}
	}
	if len(positionals) > 0 {
		options.Set("sessionId", p.Str(strings.TrimSpace(positionals[0])))
	}
	for _, flag := range []struct{ token, field string }{{"--provider", "provider"}, {"--session", "sessionId"}, {"--resume", "resumeSessionId"}} {
		if value := raw[flag.token]; value != "" {
			value = strings.TrimSpace(value)
			if flag.field == "provider" {
				value = strings.ToLower(value)
				options.Set("providerExplicit", p.Bool(true))
			}
			options.Set(flag.field, p.Str(value))
		}
	}
	if value := raw["--workers"]; value != "" {
		parsed := operations.DecimalPrefix(value)
		if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
			return options, false, fmt.Errorf("--workers must be a positive integer")
		}
		options.Set("workers", p.Num(parsed))
	}
	if options.Get("sessionId").Text == "" {
		options.Set("sessionId", options.Get("resumeSessionId"))
	}
	return options, help, nil
}
