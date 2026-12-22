package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/transcripts"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func transcriptSources(values options) ([]transcripts.SourceSpec, error) {
	out := []transcripts.SourceSpec{}
	for _, item := range values.csv("source", ",") {
		client, path, ok := strings.Cut(item, "=")
		if !ok || strings.TrimSpace(client) == "" || strings.TrimSpace(path) == "" {
			return nil, fmt.Errorf("Invalid --source %q: expected <client>=<path>", item)
		}
		out = append(out, transcripts.SourceSpec{Client: strings.ToLower(strings.TrimSpace(client)), Path: strings.TrimSpace(path)})
	}
	return out, nil
}

func transcriptsSync(ctx context.Context, data *store.Store, values options) (any, error) {
	sources, err := transcriptSources(values)
	if err != nil {
		return nil, err
	}
	opts := transcripts.Options{
		Sources:     sources,
		DerivedRoot: transcripts.DerivedRoot(data.WorkspaceRoot),
		Rebuild:     values.enabled("rebuild"),
	}
	if n, ok := values.number("max-bytes"); ok && n > 0 {
		opts.MaxRecordBytes = int(n)
	}
	summary, err := transcripts.Sync(ctx, data.WorkspaceRoot, opts)
	if err != nil {
		return nil, err
	}
	return summary, nil
}

func transcriptsQuery(data *store.Store, values options) (contextdb.Record, error) {
	rows, err := transcripts.Query(transcripts.DerivedRoot(data.WorkspaceRoot), transcripts.QueryOptions{
		Client:    strings.TrimSpace(values.text("client")),
		SessionID: strings.TrimSpace(values.text("session")),
		Query:     values.text("query"),
		Limit:     int(values.limit("limit", 0)),
	})
	if err != nil {
		return nil, err
	}
	records := make([]any, 0, len(rows))
	for _, row := range rows {
		records = append(records, row)
	}
	return contextdb.Record{"records": records, "count": len(rows)}, nil
}

func transcriptLosses(data *store.Store) (contextdb.Record, error) {
	rows, err := transcripts.Losses(transcripts.DerivedRoot(data.WorkspaceRoot))
	if err != nil {
		return nil, err
	}
	items := make([]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, row)
	}
	return contextdb.Record{"losses": items, "count": len(rows)}, nil
}
