package configuration

import (
	"context"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func (s *Service) ReadServers(ctx context.Context, landing Landing, file string) (*values.Value, Snapshot, string, error) {
	if !landing.Writable {
		return nil, Snapshot{Path: file}, "rejected", fmt.Errorf("landing-not-writable")
	}
	original, err := s.Files.Snapshot(ctx, file)
	if err != nil {
		return nil, original, "error", err
	}
	family := s.family(landing.Format)
	if family == nil {
		return nil, original, "format-not-wired", fmt.Errorf("landing-format-not-wired:%s", landing.Format)
	}
	if !original.Exists {
		return values.NewObject(), original, "absent", nil
	}
	result, err := family.Read(decodeSnapshot(original), strings.Split(landing.EntryPath, "."))
	if err != nil {
		return nil, original, "error", err
	}
	return result.Entries, original, "ok", nil
}
func (s *Service) LandingDrift() *values.Value {
	if catalog, ok := s.Catalog.(interface{ Drift() *values.Value }); ok {
		return catalog.Drift()
	}
	return values.NewArray()
}

func (s *Service) Landings(targets *values.Value) []Landing {
	result := []Landing{}
	for _, client := range []string{"codex", "claude", "gemini", "opencode", "hermes", "grok", "workbuddy", "pi", "zcode", "qoder"} {
		for _, scope := range []string{"home", "project"} {
			if landing, err := s.Catalog.Resolve(client, scope, targets); err == nil {
				result = append(result, landing)
			}
		}
	}
	return result
}
