package files

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWithLockCancellationPreservesForeignLock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), ".locks", "canonical-events.lock")
	foreign := []byte(`{"schemaVersion":1,"lockId":"foreign-fixture","pid":99999,"acquiredAt":"2026-12-01T00:00:00.000Z"}` + "\n")
	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, foreign, 0644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	taskRan := false
	errCh := make(chan error, 1)
	go func() {
		errCh <- WithLock(ctx, LockOptions{
			Path:    lockPath,
			Timeout: 10 * time.Second,
			Poll:    20 * time.Millisecond,
		}, func() error {
			taskRan = true
			return nil
		})
	}()

	select {
	case err := <-errCh:
		t.Fatalf("WithLock returned before cancellation: %v", err)
	case <-time.After(40 * time.Millisecond):
	}

	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WithLock did not return promptly after ctx cancellation")
	}

	if taskRan {
		t.Fatal("WithLock ran task while foreign lock was held")
	}
	after, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("foreign lock unreadable after cancellation: %v", err)
	}
	if !bytes.Equal(foreign, after) {
		t.Fatalf("foreign lock modified:\nbefore=%q\nafter=%q", foreign, after)
	}
}

func TestQueueTurnCancellationPreservesForeignLock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), ".locks", "canonical-events.lock")
	foreign := []byte(`{"schemaVersion":1,"lockId":"foreign-queue","pid":99999,"acquiredAt":"2026-12-01T00:00:00.000Z"}` + "\n")
	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, foreign, 0644); err != nil {
		t.Fatal(err)
	}

	holderRelease, admitted, err := QueueTurn(context.Background(), lockPath, time.Now(), time.Second)
	if err != nil || !admitted {
		t.Fatalf("holder QueueTurn failed: admitted=%v err=%v", admitted, err)
	}
	defer holderRelease()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- WithLock(ctx, LockOptions{
			Path:    lockPath,
			Timeout: 10 * time.Second,
			Poll:    20 * time.Millisecond,
		}, func() error {
			t.Error("queued waiter task must not run when cancelled")
			return nil
		})
	}()

	select {
	case err := <-errCh:
		t.Fatalf("queued waiter returned before cancellation: %v", err)
	case <-time.After(40 * time.Millisecond):
	}

	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled from queued waiter, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queued waiter did not return promptly after ctx cancellation")
	}

	after, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("foreign lock unreadable after queued cancellation: %v", err)
	}
	if !bytes.Equal(foreign, after) {
		t.Fatalf("foreign lock modified:\nbefore=%q\nafter=%q", foreign, after)
	}
}
