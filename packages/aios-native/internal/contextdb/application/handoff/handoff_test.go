package handoff

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestClaimOnceEndToEnd(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".aios", "context-db")
	cwd := t.TempDir()
	_, err := Write(root, "claude-source", Packet{
		"fromSessionId":    "claude-source",
		"agentType":        "claude-code",
		"role":             "implementer",
		"intent":           "finish v10.5",
		"progress":         "claim-once implemented",
		"nextActions":      []string{"run tests"},
		"receivingCwd":     cwd,
		"schemaVersion":    3,
		"baseRevision":     "base-1",
		"contextRevision":  "context-1",
		"packetRef":        "packet-1",
		"receiptRef":       "receipt-1",
		"verificationRefs": []string{"tests"},
	})
	if err != nil {
		t.Fatal(err)
	}
	packet, won, err := Claim(root, "claude-source", "codex-receiver", cwd)
	if err != nil || !won || Status(packet) != StatusClaimed {
		t.Fatalf("first claim: won=%v status=%s err=%v", won, Status(packet), err)
	}
	if packet["claimedBy"] != "codex-receiver" {
		t.Fatalf("claimedBy=%v", packet["claimedBy"])
	}
	if packet["schemaVersion"] != float64(3) {
		t.Fatalf("schemaVersion=%v", packet["schemaVersion"])
	}
	for key, want := range map[string]string{
		"baseRevision":    "base-1",
		"contextRevision": "context-1",
		"packetRef":       "packet-1",
		"receiptRef":      "receipt-1",
	} {
		if packet[key] != want {
			t.Fatalf("lineage %s=%v want %v", key, packet[key], want)
		}
	}
	if refs, ok := packet["verificationRefs"].([]any); !ok || len(refs) != 1 || refs[0] != "tests" {
		t.Fatalf("verificationRefs=%v", packet["verificationRefs"])
	}
	second, won, err := Claim(root, "claude-source", "third-session", cwd)
	if err != nil || won || Status(second) != StatusClaimed {
		t.Fatalf("third session must not claim again: won=%v status=%s err=%v", won, Status(second), err)
	}
	if rendered := Render(packet); rendered == "" {
		t.Fatal("expected non-empty injection")
	}
}

func TestClaimRequiresMatchingReceivingCwd(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".aios", "context-db")
	cwd := t.TempDir()
	if _, err := Write(root, "legacy", Packet{"intent": "missing cwd"}); err != nil {
		t.Fatal(err)
	}
	if _, won, err := Claim(root, "legacy", "receiver", cwd); err != nil || won {
		t.Fatalf("missing receivingCwd must not match: won=%v err=%v", won, err)
	}
	if _, won, err := ClaimLatest(root, "receiver", cwd); err != nil || won {
		t.Fatalf("missing receivingCwd must not be claimed: won=%v err=%v", won, err)
	}
}

func TestClaimLatestSkipsWrongCwdAndSuperseded(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".aios", "context-db")
	cwd := t.TempDir()
	other := t.TempDir()
	if _, err := Write(root, "wrong", Packet{"intent": "nope", "receivingCwd": other}); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(root, "good", Packet{"intent": "right", "receivingCwd": cwd}); err != nil {
		t.Fatal(err)
	}
	if _, err := Supersede(root, "good", "manual"); err != nil {
		t.Fatal(err)
	}
	if _, won, err := ClaimLatest(root, "receiver", cwd); err != nil || won {
		t.Fatalf("superseded handoff must not be claimed: won=%v err=%v", won, err)
	}
	if _, err := Write(root, "open", Packet{"intent": "claim me", "receivingCwd": cwd}); err != nil {
		t.Fatal(err)
	}
	packet, won, err := ClaimLatest(root, "receiver", cwd)
	if err != nil || !won || packet["intent"] != "claim me" {
		t.Fatalf("latest open claim failed: won=%v packet=%v err=%v", won, packet, err)
	}
}

func TestStaleHandoffLockIsReclaimed(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".aios", "context-db")
	cwd := t.TempDir()
	if _, err := Write(root, "source", Packet{"intent": "recover lock", "receivingCwd": cwd}); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(root, "sessions", "source", ".handoff.lock")
	if err := os.WriteFile(lock, []byte("dangling"), 0644); err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-2 * lockTimeout)
	if err := os.Chtimes(lock, stale, stale); err != nil {
		t.Fatal(err)
	}
	packet, won, err := Claim(root, "source", "receiver", cwd)
	if err != nil || !won || Status(packet) != StatusClaimed {
		t.Fatalf("stale lock not reclaimed: won=%v status=%s err=%v", won, Status(packet), err)
	}
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatalf("lock must be released after claim: %v", err)
	}
}

func TestWriteReplacesPacketUnderLock(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".aios", "context-db")
	first, err := Write(root, "source", Packet{"intent": "first", "agentType": "claude-code"})
	if err != nil {
		t.Fatal(err)
	}
	if first["claimStatus"] != StatusOpen {
		t.Fatalf("new packet must start open: %v", first["claimStatus"])
	}
	second, err := Write(root, "source", Packet{"intent": "second", "claimStatus": StatusClaimed})
	if err != nil {
		t.Fatal(err)
	}
	if second["intent"] != "second" || Status(second) != StatusClaimed {
		t.Fatalf("write did not persist update: %v", second)
	}
	if _, err := os.Stat(filepath.Join(root, "sessions", "source", ".handoff.lock")); !os.IsNotExist(err) {
		t.Fatalf("write leaked session lock: %v", err)
	}
}

func TestConcurrentClaimExactlyOneWinner(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".aios", "context-db")
	cwd := t.TempDir()
	if _, err := Write(root, "source", Packet{"intent": "race", "receivingCwd": cwd}); err != nil {
		t.Fatal(err)
	}
	const workers = 12
	var wg sync.WaitGroup
	wins := make(chan string, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			session := "receiver-" + string(rune('a'+id))
			_, won, err := Claim(root, "source", session, cwd)
			if err != nil {
				errs <- err
				return
			}
			if won {
				wins <- session
			}
		}(i)
	}
	wg.Wait()
	close(wins)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	count := 0
	for range wins {
		count++
	}
	if count != 1 {
		t.Fatalf("expected exactly one winner, got %d", count)
	}
}
