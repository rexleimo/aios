package cli

import (
	"fmt"
	"strings"

	m "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/management"
)

type PluginArguments struct {
	Request     m.Request
	JSON, Help  bool
	ProjectRoot string
}

// Plugin grammar historically permits unknown options, unlike MCP grammar.
func ParsePlugin(args []string) (PluginArguments, error) {
	p := PluginArguments{Request: m.Request{Action: "list"}}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		p.Request.Action = args[0]
		args = args[1:]
	}
	switch p.Request.Action {
	case "list", "install", "add", "remove", "enable", "disable", "providers", "models":
	default:
		return p, fmt.Errorf("plugin requires subcommand: list, install, add, remove, enable, disable, providers, models")
	}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		key, value, hasValue := strings.Cut(arg, "=")
		switch key {
		case "--json":
			p.JSON = true
		case "--help", "-h":
			p.Help = true
		case "--id", "--dir", "--manifest", "--source", "--ref", "--project-root":
			if !hasValue {
				if index+1 >= len(args) || strings.HasPrefix(args[index+1], "--") {
					return p, fmt.Errorf("option '%s <value>' argument missing", key)
				}
				index++
				value = args[index]
			}
			switch key {
			case "--id":
				p.Request.ID = value
			case "--dir", "--manifest":
				p.Request.Directory = value
			case "--source":
				p.Request.Source = value
			case "--ref":
				p.Request.Ref = value
			case "--project-root":
				p.ProjectRoot = value
			}
		}
	}
	return p, nil
}
