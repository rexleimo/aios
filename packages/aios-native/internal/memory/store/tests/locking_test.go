package store_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestLockCancellationAndNoSteal(t *testing.T) {
	s := fixture(t)
	locked := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		done <- s.WithRootLock(context.Background(), s.CanonicalLockOptions(), func() error {
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked

	lock := filepath.Join(s.MemoRoot, ".locks", "canonical-events.lock")
	before, err := os.ReadFile(lock)
	if err != nil {
		close(release)
		t.Fatal(err)
	}
	var metadata map[string]any
	if err = json.Unmarshal(before, &metadata); err != nil || len(metadata) != 4 || metadata["schemaVersion"] != float64(1) || metadata["lockId"] == nil || metadata["acquiredAt"] == nil {
		close(release)
		t.Fatal(string(before), err)
	}

	blocked, cancelBlocked := context.WithTimeout(context.Background(), 30*time.Millisecond)
	_, err = s.Append(blocked, map[string]any{"text": "cancelled"})
	cancelBlocked()
	if !errors.Is(err, context.DeadlineExceeded) {
		close(release)
		t.Fatal(err)
	}
	after, _ := os.ReadFile(lock)
	if !bytes.Equal(before, after) {
		close(release)
		t.Fatal("cancel removed foreign lock")
	}

	_, err = s.Append(context.Background(), map[string]any{"text": "timeout"})
	var coded *store.Error
	if !errors.As(err, &coded) || coded.Code != "AIOS_MEMO_STORAGE_LOCK_TIMEOUT" {
		close(release)
		t.Fatal(err)
	}
	after, _ = os.ReadFile(lock)
	if !bytes.Equal(before, after) {
		close(release)
		t.Fatal("timeout stole foreign lock")
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	mustAppend(t, s, map[string]any{"text": "after release"})
}

func TestConcurrentAppendSequences(t *testing.T) {
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			s, err := store.Open(store.Config{
				Workspace:    root,
				Env:          map[string]string{"AIOS_HOME": filepath.Join(root, "test-home")},
				LockTimeout:  5 * time.Second,
				PollInterval: time.Millisecond,
			})
			if err != nil {
				t.Fatal(err)
			}
			const total = 32
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			var wg sync.WaitGroup
			errs := make(chan error, total)
			for i := 0; i < total; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					_, err := s.Append(ctx, map[string]any{"storage": backend, "text": fmt.Sprintf("go-%d", i)})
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

			rows, err := s.Collect(ctx, backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != total {
				t.Fatalf("lost rows: %d", len(rows))
			}
			seen := map[int]bool{}
			for _, row := range rows {
				n := int(row["seq"].(float64))
				if n < 1 || n > total || seen[n] {
					t.Fatal("duplicate/gapped sequence", n)
				}
				seen[n] = true
			}
		})
	}
}
