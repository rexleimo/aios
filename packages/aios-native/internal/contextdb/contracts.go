// Package contextdb defines the persisted ContextDB record and sidecar boundary.
// Canonical session files stay authoritative; SQLite is a rebuildable index.
package contextdb

import "context"

type Record = map[string]any

type SearchOptions struct {
	Project   string
	SessionID string
	Role      string
	Query     string
	Kinds     []string
	Refs      []string
	Statuses  []string
	Limit     float64
}

type IndexedSeqs struct {
	EventSeq      float64
	CheckpointSeq float64
}

type IndexCounts struct {
	Sessions    int64
	Events      int64
	Checkpoints int64
}

type Index interface {
	Ensure(context.Context) error
	Recreate(context.Context) error
	UpsertSession(context.Context, Record) error
	UpsertEvent(context.Context, Record) error
	UpsertCheckpoint(context.Context, Record) error
	LatestSession(context.Context, string, string) (Record, error)
	IndexedSeqs(context.Context, string) (IndexedSeqs, error)
	SearchEvents(context.Context, SearchOptions) ([]Record, error)
	SearchCheckpoints(context.Context, SearchOptions) ([]Record, error)
	EventByID(context.Context, string) (Record, error)
	Counts(context.Context) (IndexCounts, error)
	Close() error
}

type IndexFactory func(string) (Index, error)
