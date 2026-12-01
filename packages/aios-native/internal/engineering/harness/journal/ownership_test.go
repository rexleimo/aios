package journal

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionHeartbeatStopsAndJoinsBeforeRemovingOwnRecord(t *testing.T) {
	store := Store{SessionDir: t.TempDir(), Session: "synthetic"}
	lease, err := ClaimSessionOwner(store, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Read("owner.json")
	if err != nil || record["kind"] != "session-owner" || int(record["pid"].(float64)) != os.Getpid() {
		t.Fatal(record, err)
	}
	if err = lease.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lease.done:
	default:
		t.Fatal("heartbeat goroutine not joined")
	}
	if _, err = os.Stat(filepath.Join(store.Dir(), "owner.json")); !os.IsNotExist(err) {
		t.Fatal("own heartbeat record retained", err)
	}
	if err = lease.Stop(); err != nil {
		t.Fatal("stop is not idempotent", err)
	}
}
func TestSessionHeartbeatDoesNotRemoveReplacementLease(t *testing.T) {
	store := Store{SessionDir: t.TempDir(), Session: "synthetic"}
	lease, err := ClaimSessionOwner(store, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	replacement := map[string]any{"schemaVersion": 1, "kind": "session-owner", "pid": os.Getpid(), "processStartedAt": "replacement-claim", "heartbeatAt": "replacement-heartbeat"}
	if err = store.Write("owner.json", replacement); err != nil {
		t.Fatal(err)
	}
	if err = lease.Stop(); err != nil {
		t.Fatal(err)
	}
	got, err := store.Read("owner.json")
	if err != nil || got["processStartedAt"] != "replacement-claim" {
		t.Fatal("foreign lease metadata removed", got, err)
	}
}
