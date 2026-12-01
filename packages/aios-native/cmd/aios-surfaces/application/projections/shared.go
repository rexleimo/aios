package projections

import (
	"context"
	"strings"
)

type ClientProjection struct {
	Client  string
	Request Request
}

// Declaration order mirrors CLIENT_DEFINITIONS; the original shared emitter
// promotes codex/opencode/grok ahead of the remaining AGENTS.md writers.
var agentsWriters = []string{"codex", "opencode", "grok", "hermes", "workbuddy", "pi", "zcode", "qoder"}

func PlanClientProjections(input []ClientProjection) []ClientProjection {
	winner := ""
	for _, client := range agentsWriters {
		for _, projection := range input {
			if projection.Client == client {
				winner = client
				break
			}
		}
		if winner != "" {
			break
		}
	}
	result := make([]ClientProjection, 0, len(input))
	for _, projection := range input {
		operations := []Operation{}
		for _, operation := range projection.Request.Operations {
			if strings.ReplaceAll(operation.TargetPath, "\\", "/") == "AGENTS.md" && projection.Client != winner {
				continue
			}
			operations = append(operations, operation)
		}
		request := projection.Request
		request.Operations = operations
		result = append(result, ClientProjection{Client: projection.Client, Request: request})
	}
	return result
}
func (s *Service) ApplyClientProjections(ctx context.Context, input []ClientProjection) error {
	for _, projection := range PlanClientProjections(input) {
		if _, err := s.Apply(ctx, projection.Request); err != nil {
			return err
		}
	}
	return nil
}
