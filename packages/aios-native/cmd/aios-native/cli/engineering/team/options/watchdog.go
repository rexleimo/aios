package options

import (
	"fmt"
	"math"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Registry validation stays with the canonical operations owner, as on the
// other Team CLI paths; this parser does not duplicate provider catalogue facts.
func ParseWatchdog(args []string) (j.Value, bool, error) {
	options := j.Obj(j.Field("provider", j.Str("codex")), j.Field("sessionId", j.Str("")), j.Field("resumeSessionId", j.Str("")), j.Field("workers", j.Num(2)), j.Field("json", j.Bool(false)))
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
			options.Set("json", j.Bool(true))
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
			if !strings.HasPrefix(token, "-") {
				positionals = append(positionals, args[n])
			}
		}
	}
	if len(positionals) > 0 {
		options.Set("sessionId", j.Str(text16.TrimSpace(positionals[0])))
	}
	for _, flag := range []struct{ token, field string }{{"--provider", "provider"}, {"--session", "sessionId"}, {"--resume", "resumeSessionId"}} {
		if value := raw[flag.token]; value != "" {
			value = text16.TrimSpace(value)
			if flag.field == "provider" {
				value = text16.RootLower(value)
				options.Set("providerExplicit", j.Bool(true))
			}
			options.Set(flag.field, j.Str(value))
		}
	}
	if value := raw["--workers"]; value != "" {
		parsed := operations.DecimalPrefix(value)
		if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
			return options, false, fmt.Errorf("--workers must be a positive integer")
		}
		options.Set("workers", j.Num(parsed))
	}
	if options.Get("sessionId").Text == "" {
		options.Set("sessionId", options.Get("resumeSessionId"))
	}
	return options, help, nil
}
