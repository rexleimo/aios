package store_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestJavaScriptLockCancellationAndNoSteal(t *testing.T) {
	s := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "oracle.mjs")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdin.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if err = json.NewEncoder(stdin).Encode(request(s, "hold", "file")); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() || scanner.Text() != "locked" {
		t.Fatalf("JS lock handshake: %s %s", scanner.Text(), stderr.String())
	}
	lock := filepath.Join(s.MemoRoot, ".locks", "canonical-events.lock")
	before, err := os.ReadFile(lock)
	if err != nil {
		t.Fatal(err)
	}
	var metadata map[string]any
	if err = json.Unmarshal(before, &metadata); err != nil || len(metadata) != 4 || metadata["schemaVersion"] != float64(1) || metadata["lockId"] == nil || metadata["acquiredAt"] == nil {
		t.Fatal(string(before), err)
	}
	blocked, cancelBlocked := context.WithTimeout(context.Background(), 30*time.Millisecond)
	_, err = s.Append(blocked, map[string]any{"text": "cancelled"})
	cancelBlocked()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(lock)
	if !bytes.Equal(before, after) {
		t.Fatal("cancel removed foreign lock")
	}
	_, err = s.Append(context.Background(), map[string]any{"text": "timeout"})
	var coded *store.Error
	if !errors.As(err, &coded) || coded.Code != "AIOS_MEMO_STORAGE_LOCK_TIMEOUT" {
		t.Fatal(err)
	}
	after, _ = os.ReadFile(lock)
	if !bytes.Equal(before, after) {
		t.Fatal("timeout stole foreign lock")
	}
	if _, err = fmt.Fprintln(stdin, "release"); err != nil {
		t.Fatal(err)
	}
	if !scanner.Scan() {
		t.Fatal("JS did not release", stderr.String())
	}
	mustAppend(t, s, map[string]any{"text": "after release"})
}

func TestMixedJavaScriptGoAppendSequences(t *testing.T) {
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			s := fixture(t)
			req := request(s, "many", backend)
			req["count"] = 16
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := oracleCommand(t, ctx, req)
			var output bytes.Buffer
			cmd.Stdout = &output
			cmd.Stderr = &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			errs := make(chan error, 16)
			for i := 0; i < 16; i++ {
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
			if err := cmd.Wait(); err != nil {
				t.Fatal(err, output.String())
			}
			rows, err := s.Collect(ctx, backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 32 {
				t.Fatalf("lost rows: %d", len(rows))
			}
			seen := map[int]bool{}
			for _, row := range rows {
				n := int(row["seq"].(float64))
				if n < 1 || n > 32 || seen[n] {
					t.Fatal("duplicate/gapped sequence", n)
				}
				seen[n] = true
			}
			equalJSON(t, rows, oracle(t, request(s, "collect", backend)))
		})
	}
}
