package hygiene

import (
	"context"
	"errors"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func Status(ctx context.Context, data *store.Store) (contextdb.Record, error) {
	root, err := data.Ensure(ctx)
	if err != nil {
		return nil, err
	}
	value, err := scan(ctx, data)
	if err != nil {
		return nil, err
	}
	return contextdb.Record{
		"ok": true, "workspaceRoot": data.WorkspaceRoot, "dbRoot": root,
		"sessions": value.sessions, "events": value.events, "checkpoints": value.checkpoints,
		"exports": value.exports, "staleExports": value.staleExports,
		"suspectedNoise": value.noise, "noiseReasons": value.reasons,
	}, nil
}

func PruneNoise(ctx context.Context, data *store.Store, dryRun bool) (contextdb.Record, error) {
	if !dryRun {
		return nil, errors.New("contextdb hygiene:prune-noise currently supports --dry-run only")
	}
	if _, err := data.Ensure(ctx); err != nil {
		return nil, err
	}
	value, err := scan(ctx, data)
	if err != nil {
		return nil, err
	}
	return contextdb.Record{"ok": true, "dryRun": true, "candidates": value.noise, "removed": 0, "candidateReasons": value.reasons}, nil
}

func Compact(ctx context.Context, data *store.Store, dryRun bool) (contextdb.Record, error) {
	if !dryRun {
		return nil, errors.New("contextdb hygiene:compact currently supports --dry-run only")
	}
	if _, err := data.Ensure(ctx); err != nil {
		return nil, err
	}
	value, err := scan(ctx, data)
	if err != nil {
		return nil, err
	}
	actions := []string{}
	if value.noise > 0 {
		actions = append(actions, "prune_noise_candidates")
	}
	if value.staleExports > 0 {
		actions = append(actions, "remove_stale_exports")
	}
	return contextdb.Record{
		"ok": true, "dryRun": true, "plannedActions": actions,
		"wouldRemoveNoise": value.noise, "wouldRemoveStaleExports": value.staleExports,
	}, nil
}
