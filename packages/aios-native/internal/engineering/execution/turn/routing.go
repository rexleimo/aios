package turn

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type RouteDecision struct {
	RouteMode       string `json:"routeMode"`
	TaskPrompt      string `json:"taskPrompt"`
	ExplicitTrigger bool   `json:"explicitTrigger"`
	Reason          string `json:"reason"`
	Signal          any    `json:"signal"`
}

func ResolveRoute(prompt, mode string) (RouteDecision, error) {
	prompt = text16.TrimSpace(prompt)
	if mode == "" {
		mode = "auto"
	}
	mode = text16.RootLower(text16.TrimSpace(mode))
	if !Member(mode, []string{"auto", "single", "team", "subagent", "harness"}) {
		return RouteDecision{}, fmt.Errorf("--route must be one of: auto, single, team, subagent, harness")
	}
	if matched, end := routePrefix(prompt); matched != "" {
		route := text16.RootLower(matched)
		if !Member(route, []string{"auto", "single", "team", "subagent", "harness"}) {
			return RouteDecision{}, fmt.Errorf("--route must be one of: auto, single, team, subagent, harness")
		}
		task := text16.TrimSpace(prompt[end:])
		if task == "" {
			task = prompt
		}
		return RouteDecision{route, task, true, "prompt trigger /" + route, nil}, nil
	}
	if mode != "auto" {
		return RouteDecision{mode, prompt, true, "flag route=" + mode, nil}, nil
	}
	return RouteDecision{"single", prompt, false, "no explicit route declared; program does not guess single/team/subagent/harness from free text", map[string]string{"recommendedRoute": "single"}}, nil
}

// ECMAScript /iu folds long s and Kelvin sign into ASCII for word boundaries.
// Go's regexp \b uses ASCII without that fold, and its \s omits JS whitespace.
func routePrefix(prompt string) (string, int) {
	if !strings.HasPrefix(prompt, "/") {
		return "", 0
	}
	runes := []rune(prompt[1:])
	for _, route := range []string{"single", "team", "subagent", "harness"} {
		if len(runes) < len(route) {
			continue
		}
		fold := func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r + 32
			}
			if r == 'ſ' {
				return 's'
			}
			if r == 'K' {
				return 'k'
			}
			return r
		}
		match := true
		for i, r := range route {
			if fold(runes[i]) != r {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if len(runes) > len(route) {
			r := fold(runes[len(route)])
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
				continue
			}
		}
		matched := string(runes[:len(route)])
		end := 1 + len(matched)
		for end < len(prompt) {
			r, width := utf8.DecodeRuneInString(prompt[end:])
			if r != ':' && r != '-' && !text16.IsSpace(r) {
				break
			}
			end += width
		}
		return matched, end
	}
	return "", 0
}
func Subagent(agent, provider string, env map[string]string) string {
	for _, value := range []string{env["CTXDB_ROUTE_SUBAGENT_CLIENT"], env["AIOS_SUBAGENT_CLIENT"], agent} {
		value = text16.RootLower(text16.TrimSpace(value))
		if Member(value, RuntimeIDs) {
			return value
		}
	}
	ids := map[string]string{"codex": "codex-cli", "claude": "claude-code", "gemini": "gemini-cli", "opencode": "opencode-cli", "grok": "grok-build", "zcode": "zcode-cli", "pi": "pi-coding-agent", "qoder": "qoder-cli"}
	if id := ids[provider]; id != "" {
		return id
	}
	return "codex-cli"
}
func Slice(text string, n int) string {
	units := text16.Units(text)
	if n < 0 {
		n = 0
	}
	if n > len(units) {
		n = len(units)
	}
	return text16.FromUnits(units[:n])
}
