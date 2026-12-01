package initialization

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const Marker = "<!-- AIOS: .aios/context-db/index.json -->"
const LegacyMarker = "<!-- AIOS: memory/context-db/index.json -->"

type MarkerResult struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}

// EnsureMarker preserves the source's broad read/write catch and fallback write.
// It deliberately creates no parent directory: the workspace owner runs first.
func EnsureMarker(ctx context.Context, workspace, config string, dry bool) (MarkerResult, error) {
	file, err := filepath.Abs(filepath.Join(workspace, config))
	if err != nil {
		return MarkerResult{}, err
	}
	result := MarkerResult{Path: file}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if raw, e := os.ReadFile(file); e == nil {
		text := text16.DecodeUTF8(raw)
		if strings.Contains(text, Marker) || strings.Contains(text, LegacyMarker) {
			result.Action = "skip"
			result.Reason = "marker already present"
			return result, nil
		}
	}
	if dry {
		result.Action = "would-add"
		result.Reason = "marker missing"
		return result, nil
	}
	if raw, e := os.ReadFile(file); e == nil {
		if e = os.WriteFile(file, []byte(text16.UTF8(Marker+"\n"+text16.DecodeUTF8(raw))), 0666); e == nil {
			result.Action = "prepended"
			result.Reason = "marker prepended to existing file"
			return result, nil
		}
	}
	err = os.WriteFile(file, []byte(Marker+"\n"), 0666)
	result.Action = "created"
	result.Reason = "file created with marker"
	return result, err
}
