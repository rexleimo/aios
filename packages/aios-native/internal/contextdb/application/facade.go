// Package application exposes ContextDB's finite native consumer operations.
// Argument projection uses the existing CLI owner; artifacts use the canonical
// Store's strict readers. It contains no Learning, execution or model policy.
package application

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/cli"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

type Service struct {
	Root string
	Env  map[string]string
}

func (s Service) call(ctx context.Context, args []string) (any, error) {
	var output bytes.Buffer
	args = append(args, "--workspace", s.Root)
	if err := cli.RunWithEnvironment(ctx, args, &output, s.Env); err != nil {
		return nil, err
	}
	if output.Len() == 0 {
		return map[string]any{}, nil
	}
	var parsed any
	if err := json.Unmarshal(output.Bytes(), &parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func stringify(value any) string {
	if value == nil {
		return "null"
	}
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprint(value)
}

func arguments(in map[string]any, command string, fields []string, arrays map[string]string, aliases map[string]string) ([]string, error) {
	args := []string{command}
	for _, key := range fields {
		value, exists := in[key]
		if !exists {
			continue
		}
		var text string
		if separator, ok := arrays[key]; ok {
			switch items := value.(type) {
			case []any:
				parts := make([]string, 0, len(items))
				for _, item := range items {
					if item == nil {
						parts = append(parts, "")
						continue
					}
					parts = append(parts, stringify(item))
				}
				text = strings.Join(parts, separator)
			case []string:
				text = strings.Join(items, separator)
			default:
				text = stringify(value)
			}
		} else {
			text = stringify(value)
		}
		flag := key
		if alias, ok := aliases[key]; ok {
			flag = alias
		}
		args = append(args, "--"+flag, text)
	}
	return args, nil
}

func isSlice(value any) bool {
	switch value.(type) {
	case []any, []string:
		return true
	}
	return false
}

func (s Service) invoke(ctx context.Context, in map[string]any, command string, fields []string, arrays map[string]string, aliases map[string]string) (any, error) {
	args, err := arguments(in, command, fields, arrays, aliases)
	if err != nil {
		return nil, err
	}
	return s.call(ctx, args)
}

func (s Service) Checkpoint(ctx context.Context, in map[string]any) (any, error) {
	return s.invoke(ctx, in, "checkpoint", []string{"session", "summary", "status", "verify-result", "verify-evidence", "retry-count", "elapsed-ms", "cost-total-tokens", "cost-usd", "next", "artifacts"}, map[string]string{"next": "|", "artifacts": "|"}, nil)
}
func (s Service) AddEvent(ctx context.Context, in map[string]any) (any, error) {
	fields := []string{"session", "role", "kind", "text", "environment", "outcome", "turnId", "parentTurnId", "turnType", "hindsightStatus"}
	for _, key := range []string{"refs", "workItemRefs", "nextStateRefs"} {
		if isSlice(in[key]) {
			fields = append(fields, key)
		}
	}
	return s.invoke(ctx, in, "event:add", fields, map[string]string{"refs": ",", "workItemRefs": ",", "nextStateRefs": ","}, map[string]string{"turnId": "turn-id", "parentTurnId": "parent-turn-id", "turnType": "turn-type", "hindsightStatus": "hindsight-status", "workItemRefs": "work-item-refs", "nextStateRefs": "next-state-refs"})
}
func (s Service) Search(ctx context.Context, in map[string]any) (any, error) {
	return s.invoke(ctx, in, "search", []string{"session", "query", "role", "limit", "scope", "kinds", "refs", "statuses"}, map[string]string{"kinds": ",", "refs": ",", "statuses": ","}, nil)
}
func (s Service) Sync(ctx context.Context) error {
	_, err := s.call(ctx, []string{"index:sync"})
	return err
}
func (s Service) NewSession(ctx context.Context, in map[string]any) (any, error) {
	fields := []string{"agent", "project", "goal", "session-id"}
	if isSlice(in["tags"]) {
		fields = append(fields, "tags")
	}
	return s.invoke(ctx, in, "session:new", fields, map[string]string{"tags": ","}, nil)
}
func (s Service) LatestSession(ctx context.Context, in map[string]any) (any, error) {
	return s.invoke(ctx, in, "session:latest", []string{"agent", "project"}, nil, nil)
}

func (s Service) data() (*store.Store, error) {
	return store.Open(store.Config{Workspace: s.Root, Env: s.Env})
}
func (s Service) ReadSessionArtifacts(ctx context.Context, id string) (map[string]any, error) {
	data, err := s.data()
	if err != nil {
		return nil, err
	}
	defer data.Close()
	return data.ReadSessionArtifactsOrdered(ctx, id)
}
func (s Service) FindLatestSessionMeta(ctx context.Context) (any, error) {
	data, err := s.data()
	if err != nil {
		return nil, err
	}
	defer data.Close()
	return data.FindLatestMetaOrdered(ctx)
}
func (s Service) SessionsRoot() (string, error) {
	data, err := s.data()
	if err != nil {
		return "", err
	}
	defer data.Close()
	return filepath.Join(data.Root, "sessions"), nil
}
