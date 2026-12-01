// Package application exposes ContextDB's finite native consumer operations.
// Argument projection uses the existing CLI owner; artifacts use the canonical
// Store's strict readers. It contains no Learning, execution or model policy.
package application

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/cli"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Service struct {
	Root string
	Env  map[string]string
}

func (s Service) call(ctx context.Context, args []string) (j.Value, error) {
	var output bytes.Buffer
	args = append(args, "--workspace", s.Root)
	if err := cli.RunWithEnvironment(ctx, args, &output, s.Env); err != nil {
		return j.Value{}, err
	}
	if output.Len() == 0 {
		return j.Obj(), nil
	}
	return j.Parse(output.Bytes())
}

func arguments(in j.Value, command string, fields []string, arrays map[string]string, aliases map[string]string) ([]string, error) {
	args := []string{command}
	for _, key := range fields {
		value := in.Get(key)
		if value.Kind == j.Undefined {
			continue
		}
		if separator, ok := arrays[key]; ok && value.Kind == j.Array {
			parts := []string{}
			for _, item := range value.Items {
				if item.Nullish() {
					parts = append(parts, "")
					continue
				}
				if err := item.CheckCoercion(); err != nil {
					return nil, &text16.ValueError{Name: "TypeError", Message: err.Error()}
				}
				parts = append(parts, item.JSString())
			}
			value = j.Str(strings.Join(parts, separator))
		}
		if err := value.CheckCoercion(); err != nil {
			return nil, &text16.ValueError{Name: "TypeError", Message: err.Error()}
		}
		flag := key
		if alias, ok := aliases[key]; ok {
			flag = alias
		}
		args = append(args, "--"+flag, value.JSString())
	}
	return args, nil
}

func (s Service) invoke(ctx context.Context, in j.Value, command string, fields []string, arrays map[string]string, aliases map[string]string) (j.Value, error) {
	args, err := arguments(in, command, fields, arrays, aliases)
	if err != nil {
		return j.Value{}, err
	}
	return s.call(ctx, args)
}

func (s Service) Checkpoint(ctx context.Context, in j.Value) (j.Value, error) {
	return s.invoke(ctx, in, "checkpoint", []string{"session", "summary", "status", "verify-result", "verify-evidence", "retry-count", "elapsed-ms", "cost-total-tokens", "cost-usd", "next", "artifacts"}, map[string]string{"next": "|", "artifacts": "|"}, nil)
}
func (s Service) AddEvent(ctx context.Context, in j.Value) (j.Value, error) {
	fields := []string{"session", "role", "kind", "text", "environment", "outcome", "turnId", "parentTurnId", "turnType", "hindsightStatus"}
	for _, key := range []string{"refs", "workItemRefs", "nextStateRefs"} {
		if in.Get(key).Kind == j.Array {
			fields = append(fields, key)
		}
	}
	return s.invoke(ctx, in, "event:add", fields, map[string]string{"refs": ",", "workItemRefs": ",", "nextStateRefs": ","}, map[string]string{"turnId": "turn-id", "parentTurnId": "parent-turn-id", "turnType": "turn-type", "hindsightStatus": "hindsight-status", "workItemRefs": "work-item-refs", "nextStateRefs": "next-state-refs"})
}
func (s Service) Search(ctx context.Context, in j.Value) (j.Value, error) {
	return s.invoke(ctx, in, "search", []string{"session", "query", "role", "limit", "scope", "kinds", "refs", "statuses"}, map[string]string{"kinds": ",", "refs": ",", "statuses": ","}, nil)
}
func (s Service) Sync(ctx context.Context) error {
	_, err := s.call(ctx, []string{"index:sync"})
	return err
}
func (s Service) NewSession(ctx context.Context, in j.Value) (j.Value, error) {
	fields := []string{"agent", "project", "goal", "session-id"}
	if in.Get("tags").Kind == j.Array {
		fields = append(fields, "tags")
	}
	return s.invoke(ctx, in, "session:new", fields, map[string]string{"tags": ","}, nil)
}
func (s Service) LatestSession(ctx context.Context, in j.Value) (j.Value, error) {
	return s.invoke(ctx, in, "session:latest", []string{"agent", "project"}, nil, nil)
}

func (s Service) data() (*store.Store, error) {
	return store.Open(store.Config{Workspace: s.Root, Env: s.Env})
}
func (s Service) ReadSessionArtifacts(ctx context.Context, id string) (j.Value, error) {
	data, err := s.data()
	if err != nil {
		return j.Value{}, err
	}
	defer data.Close()
	return data.ReadSessionArtifactsOrdered(ctx, id)
}
func (s Service) FindLatestSessionMeta(ctx context.Context) (j.Value, error) {
	data, err := s.data()
	if err != nil {
		return j.Value{}, err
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
