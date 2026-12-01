// Package clients adapts the current canonical Execution client metadata for Model Router.
// Selection policy remains in selection; this package only exposes declared facts.
package clients

import (
	"context"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/selection"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Catalogue struct{ registry.Catalogue }

func New() (*Catalogue, error) {
	return &Catalogue{}, nil
}
func (c *Catalogue) Facts(ctx context.Context, id string) (selection.ClientFacts, error) {
	if err := ctx.Err(); err != nil {
		return selection.ClientFacts{}, err
	}
	v, err := c.Model(ctx, text16.RootLower(text16.TrimSpace(id)))
	return selection.ClientFacts{Relay: v.Relay, Protocols: append([]string{}, v.Protocols...), ModelFlag: v.ModelFlag}, err
}
func (c *Catalogue) ProviderClient(ctx context.Context, provider string) (string, error) {
	v, err := c.Provider(ctx, text16.RootLower(text16.TrimSpace(provider)))
	return v.Agent, err
}

// Command is display-only. No caller may parse this string into execution argv.
func (c *Catalogue) Command(model j.Value, role, task string) string {
	cli := model.Get("cli")
	prompt := fmt.Sprintf(`"[%s] %s"`, role, task)
	if !cli.Truthy() {
		return "claude --dangerously-skip-permissions -p " + prompt
	}
	stringOf := func(v j.Value) string {
		if !v.Truthy() {
			return ""
		}
		return v.JSString()
	}
	command, template := stringOf(cli.Get("command")), text16.TrimSpace(stringOf(cli.Get("argsTemplate")))
	arg, value := stringOf(cli.Get("modelArg")), stringOf(cli.Get("modelValue"))
	parts := []string{command}
	if arg != "" && value != "" && !strings.Contains(template, arg) && !strings.Contains(template, value) {
		parts = append(parts, arg, value)
	}
	v, _ := c.Presentation(context.Background(), "", command)
	if template == "" {
		parts = append(parts, v.Unattended...)
		parts = append(parts, "-p")
	} else {
		tokens := strings.FieldsFunc(template, func(r rune) bool {
			return r == '\ufeff' || r != '\u0085' && strings.ContainsRune(" \t\n\r\v\f\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000", r)
		})
		missing := []string{}
		for _, a := range v.Unattended {
			found := false
			for _, t := range tokens {
				found = found || a == t
			}
			if !found {
				missing = append(missing, a)
			}
		}
		at := len(tokens)
		for i, t := range tokens {
			if t == "-p" || t == "--print" || t == "--prompt" {
				at = i
				break
			}
		}
		if at == len(tokens) && v.InsertAfter != "" && len(tokens) > 0 && tokens[0] == v.InsertAfter {
			at = 1
		}
		combined := append([]string{}, tokens[:at]...)
		combined = append(combined, missing...)
		combined = append(combined, tokens[at:]...)
		parts = append(parts, strings.Join(combined, " "))
	}
	return strings.Join(append(parts, prompt), " ")
}
