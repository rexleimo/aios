package process

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"testing"
)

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
