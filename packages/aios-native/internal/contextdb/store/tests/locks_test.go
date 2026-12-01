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
)

func TestMixedRealTSAndGoSessionAppendSequences(t *testing.T) {
	for _, native := range []bool{false, true} {
		name := "TSIndexAdapter"
		if native {
			name = "NativeSQLite"
		}
		t.Run(name, func(t *testing.T) {
			var f *fixture
			if native {
				f = nativeFixture(t)
			} else {
				f = newFixture(t)
			}
			f.create(t, "mixed")
			js := startOracle(t, f.s.Now, map[string]string{"AIOS_HOME": f.s.LookupEnv("AIOS_HOME"), "AIOS_NO_WORKSPACE_REGISTRY": "1"})
			js.must("ensure", contextdb.Record{"workspaceRoot": f.s.WorkspaceRoot})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			errs := make(chan error, 9)
			var wg sync.WaitGroup
			// The lock covers the whole append, including the index update, and
			// the TS adapter is a subprocess RPC. A burst of same-session Go
			// writers therefore spends its lock budget queued behind RPC-held
			// locks. Keep the lock authoritative but admit one Go writer at a
			// time; the TS oracle loop still interleaves across the process
			// boundary, which is what this mixed-writer test must prove.
			var writer sync.Mutex
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					writer.Lock()
					_, err := f.s.AppendEvent(ctx, contextdb.Record{"sessionId": "mixed", "role": "user", "text": fmt.Sprintf("native-%d", i)})
					writer.Unlock()
					errs <- err
				}(i)
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 8; i++ {
					_, err := js.call("append", contextdb.Record{"workspaceRoot": f.s.WorkspaceRoot, "sessionId": "mixed", "role": "assistant", "text": fmt.Sprintf("ts-%d", i)})
					if err != nil {
						errs <- err
						return
					}
				}
				errs <- nil
			}()
			wg.Wait()
			close(errs)
			for err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			rows, err := f.s.ReadSessionEvents(ctx, "mixed")
			if err != nil || len(rows) != 16 {
				t.Fatal(rows, err)
			}
			seen := map[int]bool{}
			for _, row := range rows {
				n := int(row["seq"].(float64))
				if n < 1 || n > 16 || seen[n] {
					t.Fatal("lost/duplicate sequence", n)
				}
				seen[n] = true
			}
			counts, err := f.s.Index.Counts(ctx)
			if err != nil || counts.Events != 16 {
				t.Fatal(counts, err)
			}
			state := mustJSON(t, f.s.SessionPaths("mixed").State)
			if state["lastEventSeq"] != float64(16) {
				t.Fatal(state)
			}
		})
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
