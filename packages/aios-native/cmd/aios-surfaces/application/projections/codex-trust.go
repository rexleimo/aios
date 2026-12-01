package projections

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type VolatilityPort interface {
	IsVolatileRoot(context.Context, []byte) ([]byte, error)
}
type CodexTrustRequest struct {
	RootDir, TargetPath, TmpDir string
	Env                         map[string]string
	Previous                    string
}
type CodexTrustResult struct{ Text, Status, Reason string }

// This renderer owns project trust only. MCP registration continues through the
// canonical Configuration document/landing/writer port, never a second editor.
func RenderCodexProjectTrust(ctx context.Context, owner VolatilityPort, request CodexTrustRequest) (CodexTrustResult, error) {
	result := CodexTrustResult{Text: request.Previous, Status: "reused"}
	if owner == nil {
		return result, fmt.Errorf("canonical Configuration volatility owner unavailable")
	}
	volatile := func(file string) (bool, error) {
		raw, err := json.Marshal(map[string]any{"path": file, "rootDir": request.RootDir, "tmpDir": request.TmpDir, "env": request.Env})
		if err != nil {
			return false, err
		}
		response, err := owner.IsVolatileRoot(ctx, raw)
		if err != nil {
			return false, err
		}
		var value struct{ Volatile bool }
		if err = json.Unmarshal(response, &value); err != nil {
			return false, err
		}
		return value.Volatile, nil
	}
	rootVolatile, err := volatile(request.RootDir)
	if err != nil {
		return result, err
	}
	targetVolatile, err := volatile(request.TargetPath)
	if err != nil {
		return result, err
	}
	if rootVolatile && !targetVolatile {
		result.Status = "skipped"
		result.Reason = "volatile-root"
		return result, nil
	}
	key, err := json.Marshal(request.RootDir)
	if err != nil {
		return result, err
	}
	section := "[projects." + string(key) + "]\ntrust_level = \"trusted\"\n"
	// Replace only a matching project table; preserve every unrelated byte.
	rows := strings.SplitAfter(request.Previous, "\n")
	out := strings.Builder{}
	skip := false
	for _, row := range rows {
		trimmed := strings.TrimSpace(row)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			skip = false
			header := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			if strings.HasPrefix(header, "projects.") {
				raw := strings.TrimSpace(strings.TrimPrefix(header, "projects."))
				decoded := ""
				if strings.HasPrefix(raw, "\"") {
					_ = json.Unmarshal([]byte(raw), &decoded)
				} else if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
					decoded = strings.ReplaceAll(raw[1:len(raw)-1], "''", "'")
				} else {
					decoded = raw
				}
				skip = decoded == request.RootDir
			}
		}
		if !skip {
			out.WriteString(row)
		}
	}
	prefix := out.String()
	if prefix != "" && !strings.HasSuffix(prefix, "\n") {
		prefix += "\n"
	}
	result.Text = prefix + section
	if result.Text != request.Previous {
		result.Status = "updated"
		if request.Previous == "" {
			result.Status = "created"
		}
	}
	return result, nil
}
