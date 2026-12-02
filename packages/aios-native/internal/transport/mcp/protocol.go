package mcp

import (
	"fmt"

	xunicode "golang.org/x/text/encoding/unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

var shellTool = map[string]any{
	"name":        "aios_shell",
	"description": "Execute shell commands through the AIOS MCP server. Use this instead of the host Bash tool for all non-interactive commands. Supports environment variable prefixes, chained commands with && and ||, and common shell operations.",
	"inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"command": map[string]any{"type": "string", "description": "Shell command to execute"},
			"cwd":     map[string]any{"type": "string", "description": "Working directory (defaults to project root or CWD)"},
			"timeout": map[string]any{"type": "number", "description": "Timeout in milliseconds (default: 120000)"},
		},
		"required": []string{"command"},
	},
}

func content(result shell.Result) map[string]any {
	items := []map[string]string{}
	stdout, _ := xunicode.UTF8.NewDecoder().String(result.Stdout)
	stderr, _ := xunicode.UTF8.NewDecoder().String(result.Stderr)
	text := stdout
	switch {
	case result.Cancelled:
		text = "Command cancelled by client interrupt\n" + stdout + stderr
	case result.ExitCode != 0:
		suffix := ""
		if result.TimedOut {
			suffix = " (timed out)"
		}
		text = fmt.Sprintf("Exit code: %d%s\n%s\n%s", result.ExitCode, suffix, stderr, stdout)
	case result.Stderr != "":
		items = append(items, map[string]string{"type": "text", "text": stdout})
		text = "[stderr] " + stderr
	}
	items = append(items, map[string]string{"type": "text", "text": text})
	if result.Truncated {
		items = append(items, map[string]string{"type": "text", "text": "[output truncated: retained limit is 8 MiB; command pipes were fully drained]"})
	}
	return map[string]any{"content": items}
}
