package store_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestConcurrentSessionAppendSequences(t *testing.T) {
	f := newFixture(t)
	f.create(t, "concurrent")
	env := map[string]string{
		"AIOS_HOME":                  f.s.LookupEnv("AIOS_HOME"),
		"AIOS_NO_WORKSPACE_REGISTRY": "1",
	}
	peer, err := store.Open(store.Config{
		Workspace:    f.s.WorkspaceRoot,
		Env:          env,
		Now:          f.s.Now,
		LockTimeout:  5 * time.Second,
		IndexFactory: func(path string) (contextdb.Index, error) { return sqlite.Open(path) },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := peer.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := peer.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const perStore = 8
	errs := make(chan error, perStore*2)
	var wg sync.WaitGroup
	for i := 0; i < perStore; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			_, err := f.s.AppendEvent(ctx, contextdb.Record{
				"sessionId": "concurrent",
				"role":      "user",
				"text":      fmt.Sprintf("primary-%d", i),
			})
			errs <- err
		}(i)
		go func(i int) {
			defer wg.Done()
			_, err := peer.AppendEvent(ctx, contextdb.Record{
				"sessionId": "concurrent",
				"role":      "assistant",
				"text":      fmt.Sprintf("peer-%d", i),
			})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	rows, err := f.s.ReadSessionEvents(ctx, "concurrent")
	if err != nil || len(rows) != perStore*2 {
		t.Fatal(rows, err)
	}
	seen := map[int]bool{}
	for _, row := range rows {
		n := int(row["seq"].(float64))
		if n < 1 || n > perStore*2 || seen[n] {
			t.Fatal("lost/duplicate sequence", n)
		}
		seen[n] = true
	}
	counts, err := f.s.Index.Counts(ctx)
	if err != nil || counts.Events != perStore*2 {
		t.Fatal(counts, err)
	}
	state := mustJSON(t, f.s.SessionPaths("concurrent").State)
	if state["lastEventSeq"] != float64(perStore*2) {
		t.Fatal(state)
	}
	if _, err := os.Stat(filepath.Join(f.s.SessionPaths("concurrent").Dir, ".session.lock")); !os.IsNotExist(err) {
		t.Fatal("lock leaked", err)
	}
}

func TestSessionLockCancellationPreservesForeignFileAndEmptyOwnedLock(t *testing.T) {
	f := newFixture(t)
	f.create(t, "locked")
	path := filepath.Join(f.s.SessionPaths("locked").Dir, ".session.lock")
	handle, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = handle.WriteString("foreign lock"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handle.Close(); _ = os.Remove(path) })
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = f.s.AppendEvent(ctx, contextdb.Record{"sessionId": "locked", "role": "user", "text": "cancelled"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if read(t, path) != "foreign lock" {
		t.Fatal("foreign lock changed")
	}
	if err = handle.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f.s.Index = &lockObserver{Index: f.s.Index, t: t, path: path}
	if _, err = f.s.AppendEvent(context.Background(), contextdb.Record{"sessionId": "locked", "role": "user", "text": "successful"}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("owned lock leaked", err)
	}
}

type lockObserver struct {
	contextdb.Index
	t    *testing.T
	path string
}

func (i *lockObserver) UpsertEvent(ctx context.Context, row contextdb.Record) error {
	if content := read(i.t, i.path); content != "" {
		i.t.Errorf("ContextDB lock must remain empty, got %q", content)
	}
	return i.Index.UpsertEvent(ctx, row)
}
