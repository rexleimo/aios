package routing

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"strings"
	"unicode"
)

// This is source presentation only. Invocation flags are never taken from this
// rendered string; the Execution profile owner builds the actual argv.
func command(model j.Value, kind, task string, view ClientView) string {
	cli := model.Get("cli")
	if cli.Nullish() {
		return `claude --dangerously-skip-permissions -p "[` + kind + `] ` + task + `"`
	}
	name, template, arg, value := str(cli.Get("command")), str(cli.Get("argsTemplate")), str(cli.Get("modelArg")), str(cli.Get("modelValue"))
	parts := []string{name}
	if arg != "" && value != "" && !strings.Contains(template, arg) && !strings.Contains(template, value) {
		parts = append(parts, arg, value)
	}
	if template != "" {
		tokens := strings.FieldsFunc(template, func(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) })
		missing := []string{}
		for _, item := range view.Unattended {
			found := false
			for _, old := range tokens {
				found = found || old == item
			}
			if !found {
				missing = append(missing, item)
			}
		}
		if len(missing) > 0 {
			at := len(tokens)
			for n, token := range tokens {
				if token == "-p" || token == "--print" || token == "--prompt" {
					at = n
					break
				}
			}
			if at == len(tokens) && len(tokens) > 0 && view.InsertAfter != "" && tokens[0] == view.InsertAfter {
				at = 1
			}
			tokens = append(append(append([]string{}, tokens[:at]...), missing...), tokens[at:]...)
		}
		parts = append(parts, strings.Join(tokens, " "))
	} else {
		parts = append(parts, view.Unattended...)
		parts = append(parts, "-p")
	}
	parts = append(parts, `"[`+kind+`] `+task+`"`)
	return strings.Join(parts, " ")
}
