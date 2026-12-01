package entropy

import (
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func Normalize(options Options) (Options, error) {
	options.SessionID = text16.TrimSpace(options.SessionID)
	if options.Mode == "" {
		options.Mode = "auto"
	}
	options.Mode = strings.ToLower(text16.TrimSpace(options.Mode))
	switch options.Mode {
	case "dry-run", "auto", "off":
	default:
		return options, fmt.Errorf("--mode must be one of: dry-run, auto, off")
	}
	if options.Retain <= 0 {
		options.Retain = 5
	}
	if options.MinAgeHours <= 0 {
		options.MinAgeHours = 24
	}
	if options.SessionID == "" && options.Mode != "off" {
		return options, fmt.Errorf("entropy-gc requires --session unless mode=off")
	}
	return options, nil
}
