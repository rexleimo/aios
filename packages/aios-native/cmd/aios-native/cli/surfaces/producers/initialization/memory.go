package initialization

import (
	"context"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	workspace "github.com/rexleimo/aios/packages/aios-native/internal/memory/application/workspace"
	memostore "github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

// CanonicalMemory owns no paths or record format. Every write delegates to the
// actual admitted Memo/ContextDB implementation, including workspace registration
// metadata, active skill index and workspace-memory Care session.
type CanonicalMemory struct {
	Context *contextstore.Store
	Memo    *memostore.Store
}

func NewCanonicalMemory(root string, env map[string]string, clock func() time.Time) (*CanonicalMemory, error) {
	data, err := contextstore.Open(contextstore.Config{Workspace: root, Env: env, Now: clock, IndexFactory: func(file string) (contextdb.Index, error) { return sqlite.Open(file) }})
	if err != nil {
		return nil, err
	}
	memo, err := memostore.Open(memostore.Config{Workspace: root, Env: env})
	if err != nil {
		data.Close()
		return nil, err
	}
	return &CanonicalMemory{Context: data, Memo: memo}, nil
}
func (m *CanonicalMemory) InitializeWorkspace(ctx context.Context) (bool, error) {
	return m.Context.InitializeWorkspace(ctx)
}
func (m *CanonicalMemory) RebuildSkillIndex(ctx context.Context) (int, error) {
	return m.Context.RebuildSkillIndex(ctx)
}
func (m *CanonicalMemory) EnsureWorkspaceMemory(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := workspace.Ensure(m.Memo, "default", workspace.Care)
	return err
}
func (m *CanonicalMemory) Close() error { return m.Context.Close() }
