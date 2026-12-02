package process

import (
	"bufio"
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

func TestMetadataFrameLeavesBufferedInputUntouched(t *testing.T) {
	spec := Spec{Path: "executable", Args: []string{"two words", "line\nbreak"}, Env: []string{}}
	spec.Input = []byte("\x00\xff\n{\"Path\":\"not metadata\"}\n")
	frame, err := metadata(spec)
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReaderSize(bytes.NewReader(append(frame, spec.Input...)), 4096)
	got, err := readMetadata(reader)
	if err != nil {
		t.Fatal(err)
	}
	input, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(input, spec.Input) || got.Input != nil || got.Env == nil {
		t.Fatalf("metadata/input boundary changed: spec=%#v input=%q error=%v", got, input, err)
	}
}

func TestWorkerMetadataParsingIsBoundedAndRedacted(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{"oversized", strings.Repeat("x", metadataLimit+1), "4 MiB"},
		{"incomplete", `{"Path":"secret-path"}`, "incomplete"},
		{"malformed", "secret-metadata\n", "invalid"},
		{"trailing", "{\"Path\":\"secret-path\"}{}\n", "invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := readMetadata(bufio.NewReaderSize(strings.NewReader(test.input), 4096))
			if err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "secret-") {
				t.Fatalf("metadata error: %v", err)
			}
		})
	}
}

func TestMetadataAcceptsItsExactLimit(t *testing.T) {
	spec := Spec{Path: "executable", Args: []string{""}}
	frame, err := metadata(spec)
	if err != nil {
		t.Fatal(err)
	}
	spec.Args[0] = strings.Repeat("x", metadataLimit-len(frame))
	frame, err = metadata(spec)
	if err != nil || len(frame) != metadataLimit {
		t.Fatalf("exact metadata limit: size=%d err=%v", len(frame), err)
	}
	if _, err := readMetadata(bufio.NewReader(bytes.NewReader(frame))); err != nil {
		t.Fatal(err)
	}
	spec.Args[0] += "x"
	if _, err := metadata(spec); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("metadata overflow: %v", err)
	}
}

func TestWorkerInputLimitReportsOverflow(t *testing.T) {
	for _, extra := range []int{0, 1} {
		reader := &boundedInput{reader: bytes.NewReader(make([]byte, inputLimit+extra)), remaining: inputLimit}
		n, err := io.Copy(io.Discard, reader)
		if n != inputLimit || (extra == 0 && err != nil) || (extra == 1 && (err == nil || !strings.Contains(err.Error(), "8 MiB"))) {
			t.Fatalf("input limit: extra=%d size=%d err=%v", extra, n, err)
		}
	}
}
