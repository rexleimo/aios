// Package views reads operational projections through canonical ContextDB paths.
// It never grants process, workflow, or candidate-promotion authority.
package views

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

func text(v j.Value) string { return text16.TrimSpace(j.Coalesce(v, j.Str("")).JSString()) }
func object(v j.Value) bool { return v.Kind == j.Object || v.Kind == j.Array }
func safeJSON(file string) j.Value {
	raw, err := os.ReadFile(file)
	if err != nil {
		return j.Value{Kind: j.Null}
	}
	v, err := j.Parse([]byte(text16.DecodeUTF8(raw)))
	if err != nil {
		return j.Value{Kind: j.Null}
	}
	return v
}
func descending(values []string) {
	c := collate.New(language.AmericanEnglish)
	sort.SliceStable(values, func(a, b int) bool { return c.CompareString(values[b], values[a]) < 0 })
}

// Sessions preserves the source scan window: only the first limit*4 directory
// names are inspected before agent filtering and timestamp-string sorting.
func (o *Operations) Sessions(ctx context.Context, data *store.Store, agent string, limit int) ([]j.Value, error) {
	now := time.Now
	if o.CacheNow != nil {
		now = o.CacheNow
	}
	names := o.files.SessionNames(filepath.Join(data.Root, "sessions"), now())
	limit = max(1, limit)
	scan := len(names)
	if limit <= len(names)/4 {
		scan = limit * 4
	}
	names = names[:scan]
	records := []j.Value{}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		meta := o.files.JSON(data.SessionPaths(name).Meta)
		if !object(meta) || agent != "" && text(meta.Get("agent")) != agent {
			continue
		}
		row := j.Obj()
		for _, key := range meta.Keys() {
			row.Set(key, meta.Get(key))
		}
		id := text(meta.Get("sessionId"))
		if id == "" {
			id = name
		}
		stamp := text(meta.Get("updatedAt"))
		if stamp == "" {
			stamp = text(meta.Get("createdAt"))
		}
		row.Set("sessionId", j.Str(id))
		row.Set("updatedAt", j.Str(stamp))
		records = append(records, row)
	}
	c := collate.New(language.AmericanEnglish)
	sort.SliceStable(records, func(a, b int) bool {
		return c.CompareString(text(records[b].Get("updatedAt")), text(records[a].Get("updatedAt"))) < 0
	})
	return records[:min(len(records), limit)], nil
}

type Selection struct{ Session, Provider, Agent, Source string }

func (o *Operations) selectSession(ctx context.Context, data *store.Store, explicit, provider, agent string) (Selection, error) {
	if explicit != "" {
		return Selection{explicit, provider, "", "explicit"}, nil
	}
	if provider != "" {
		records, err := o.Sessions(ctx, data, agent, 1)
		if err != nil {
			return Selection{}, err
		}
		if len(records) > 0 {
			return Selection{text(records[0].Get("sessionId")), provider, agent, "provider-latest"}, nil
		}
	}
	records, err := o.Sessions(ctx, data, "", 1)
	if err != nil {
		return Selection{}, err
	}
	if len(records) > 0 {
		runtime := text(records[0].Get("agent"))
		inferred, _, err := o.Registry.FromRuntime(ctx, runtime)
		if err != nil {
			return Selection{}, err
		}
		return Selection{text(records[0].Get("sessionId")), inferred, runtime, "any-latest"}, nil
	}
	return Selection{"", provider, agent, "none"}, nil
}
