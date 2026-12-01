// Package dashboard projects existing public observations into a static dashboard.
// It never activates Rex, signals a process or writes control state.
package dashboard

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type DreamPort interface {
	Proposals(context.Context) ([]map[string]any, error)
}
type ProbePort interface {
	Probe(context.Context, string) (map[string]any, error)
}
type Dashboard struct {
	Data   *store.Store
	Dream  DreamPort
	Probes ProbePort
	Now    func() time.Time
}

func object(file string) j.Value {
	raw, err := os.ReadFile(file)
	if err != nil {
		return j.Value{}
	}
	value, err := j.Parse(raw)
	if err != nil {
		return j.Value{}
	}
	return value
}

func (d Dashboard) Collect(ctx context.Context) (map[string]any, error) {
	if d.Data == nil {
		return nil, errors.New("dashboard requires canonical ContextDB path owner")
	}
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	sessions := []map[string]any{}
	entries, err := os.ReadDir(filepath.Join(d.Data.Root, "sessions"))
	if err == nil {
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !entry.IsDir() {
				continue
			}
			view := journal.Store{SessionDir: d.Data.SessionPaths(entry.Name()).Dir, Session: entry.Name(), WorkspaceRoot: d.Data.WorkspaceRoot}
			summary, err := view.Summary()
			if err != nil {
				return nil, err
			}
			if summary == nil {
				continue
			}
			status, err := view.Status(summary)
			if err != nil {
				return nil, err
			}
			if status != nil {
				sessions = append(sessions, status)
			}
		}
	}
	workItems, settlements := []j.Value{}, []j.Value{}
	root := filepath.Join(d.Data.WorkspaceRoot, ".rex-harness")
	if entries, err := os.ReadDir(filepath.Join(root, "workflows")); err == nil {
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			value := object(filepath.Join(root, "workflows", entry.Name()))
			if value.Get("kind").Text == "rex.standalone-work-item.v1" {
				workItems = append(workItems, value)
			}
		}
	}
	// A malformed settlement file aborts this source collection loop, retaining
	// earlier files. Never silently continue into later files after the failure.
	if entries, err := os.ReadDir(filepath.Join(root, "settlements")); err == nil {
	settlementFiles:
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".ndjson") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, "settlements", entry.Name()))
			if err != nil {
				break
			}
			rows := []j.Value{}
			for _, line := range strings.Split(string(raw), "\n") {
				if text16.TrimSpace(line) == "" {
					continue
				}
				value, err := j.Parse([]byte(line))
				if err != nil {
					break settlementFiles
				}
				rows = append(rows, value)
			}
			for _, row := range rows[max(0, len(rows)-20):] {
				value := j.Obj(j.Field("workflowActivationId", j.Str(strings.TrimSuffix(entry.Name(), ".ndjson"))))
				for _, key := range row.Keys() {
					value.Set(key, row.Get(key))
				}
				settlements = append(settlements, value)
			}
		}
	}
	comparator := collate.New(language.AmericanEnglish)
	sort.SliceStable(settlements, func(a, b int) bool {
		return comparator.CompareString(j.First(settlements[a].Get("settledAt"), j.Str("")).JSString(), j.First(settlements[b].Get("settledAt"), j.Str("")).JSString()) < 0
	})
	settlements = settlements[max(0, len(settlements)-20):]
	byStatus := map[string]int{}
	count := 0
	if d.Dream != nil {
		if proposals, err := d.Dream.Proposals(ctx); err == nil {
			count = len(proposals)
			for _, proposal := range proposals {
				raw, err := text16.Marshal(proposal)
				if err != nil {
					return nil, err
				}
				value, err := j.Parse(raw)
				if err != nil {
					return nil, err
				}
				byStatus[value.Get("status").JSString()]++
			}
		}
	}
	probes := []map[string]any{}
	if d.Probes == nil {
		return nil, errors.New("canonical host-version probe binding unavailable")
	}
	for _, host := range []string{"codex", "pi"} {
		probe, err := d.Probes.Probe(ctx, host)
		if err != nil {
			return nil, err
		}
		probes = append(probes, probe)
	}
	return map[string]any{"generatedAt": now().UTC().Format("2006-01-02T15:04:05.000Z"), "sessions": sessions, "rex": map[string]any{"workItems": workItems, "settlements": settlements}, "dream": map[string]any{"proposalCount": count, "byStatus": byStatus}, "probes": probes}, nil
}

func (d Dashboard) Dashboard(ctx context.Context) (map[string]any, error) {
	data, err := d.Collect(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := text16.Marshal(data)
	if err != nil {
		return nil, err
	}
	value, err := j.Parse(raw)
	if err != nil {
		return nil, err
	}
	target := filepath.Join(d.Data.Root, "harness", "dashboard.html")
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(target, []byte(Render(value)), 0644); err != nil {
		return nil, err
	}
	return map[string]any{"target": target, "data": data}, nil
}
