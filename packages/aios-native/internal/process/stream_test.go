package process

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestInteractiveInputExceedsFiniteCommandBudget(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	reader, writer := io.Pipe()
	defer writer.Close()
	var stdout, stderr bytes.Buffer
	cmd, cleanup, err := StartStream(ctx, fixtureSpec("inspect", "streamed arg"), reader, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	block := strings.Repeat("stream🙂\n", 64*1024)
	digest := sha256.New()
	total := 0
	for total <= inputLimit {
		n, err := io.WriteString(writer, block)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(digest, block)
		total += n
	}
	_ = writer.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("streaming child: %v, %s", err, &stderr)
	}
	var result observation
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode output: %v, %s", err, &stdout)
	}
	if result.Length != total || result.Digest != fmt.Sprintf("%x", digest.Sum(nil)) || len(result.Args) != 1 || result.Args[0] != "streamed arg" {
		t.Fatalf("stream was truncated or changed: %+v, bytes=%d", result, total)
	}
}

func TestInteractiveUpstreamExitDoesNotWaitForClientEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reader, writer := io.Pipe()
	defer writer.Close()
	var stderr bytes.Buffer
	cmd, cleanup, err := StartStream(ctx, fixtureSpec("exit"), reader, io.Discard, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	started := time.Now()
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 23 {
		t.Fatalf("upstream exit: %v, %s", err, &stderr)
	}
	cleanup()
	if time.Since(started) > 2*time.Second {
		t.Fatal("upstream exit waited for client EOF")
	}
	if _, err := writer.Write([]byte("after exit")); err == nil {
		t.Fatal("stream input remained writable after cleanup")
	}
}
