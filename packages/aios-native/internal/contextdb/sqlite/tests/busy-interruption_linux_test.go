//go:build linux && amd64

package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cache "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"golang.org/x/sys/unix"
	"modernc.org/sqlite"
)

func TestBusyTimeoutSurvivesRuntimeSignals(t *testing.T) {
	// Lock the goroutine actually calling the public cache, not its parent.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "signaled.sqlite")
	db, err := cache.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	checkRaw(t, file, func(raw rawDB) {
		if _, err := raw.Exec("BEGIN IMMEDIATE"); err != nil {
			t.Fatal(err)
		}
		defer raw.Exec("ROLLBACK")
		pid, tid := os.Getpid(), unix.Gettid()
		stop, done := make(chan struct{}), make(chan struct{})
		var sent atomic.Int64
		go func() {
			defer close(done)
			tick := time.NewTicker(time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-stop:
					return
				case <-tick.C:
					data, err := os.ReadFile("/proc/self/task/" + strconv.Itoa(tid) + "/syscall")
					if err == nil && (strings.HasPrefix(string(data), "35 ") || strings.HasPrefix(string(data), "230 ")) {
						if unix.Tgkill(pid, tid, unix.SIGURG) == nil {
							sent.Add(1)
						}
					}
				}
			}
		}()
		start := time.Now()
		err := db.UpsertEvent(ctx, event("signaled", 1, 1, "note", "blocked write", []string{"one"}))
		elapsed := time.Since(start)
		close(stop)
		<-done
		if sent.Load() == 0 {
			t.Fatal("signal fixture did not observe and interrupt an owned SQLite sleep")
		}
		var driverError *sqlite.Error
		if !errors.As(err, &driverError) || driverError.Code() != 5 {
			t.Fatalf("contended write: %T %v; want SQLITE_BUSY (5)", err, err)
		}
		if elapsed < 4500*time.Millisecond || elapsed > 10*time.Second {
			t.Errorf("busy_timeout=5000 elapsed %s under %d runtime signals: %v", elapsed, sent.Load(), err)
		}
		for _, table := range []string{"events", "event_refs", "events_fts"} {
			assertScalar(t, raw, fmt.Sprintf("SELECT count(*) FROM %s", table), int64(0))
		}
		t.Logf("5000ms public cache contention: elapsed=%s signals=%d code=%d", elapsed, sent.Load(), driverError.Code())
	})
	if err := db.UpsertEvent(ctx, event("signaled", 1, 1, "note", "write succeeds", []string{"one"})); err != nil {
		t.Fatal(err)
	}
	checkRaw(t, file, func(raw rawDB) {
		for _, table := range []string{"events", "event_refs", "events_fts"} {
			assertScalar(t, raw, fmt.Sprintf("SELECT count(*) FROM %s", table), int64(1))
		}
	})
}
