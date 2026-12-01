package jsonrpc_test

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/jsonrpc"
)

type byteReader struct{ data []byte }

func (r *byteReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	p[0] = r.data[0]
	r.data = r.data[1:]
	return 1, nil
}

type failingReader struct {
	data    []byte
	failure error
}

func (r *failingReader) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.failure
	}
	return n, nil
}

func TestFramingDecodesOnlyCompleteLinesAndPreservesJSTrim(t *testing.T) {
	input := []byte("\ufeff\u00a0\r\n \t{\"text\":\"")
	input = append(input, 0xe2, 0x82, 0xac, 0xff, 0xff)
	input = append(input, []byte("\"}\r\n\u0085\n\u3000last\u2029")...)
	want := []string{`{"text":"€��"}`, "\u0085", "last"}
	got := []string{}
	err := jsonrpc.EachLine(&byteReader{data: input}, func(line []byte) error { got = append(got, string(line)); return nil })
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("frames=%q want=%q error=%v", got, want, err)
	}
}

func TestFramingHasNoFixedSizeLimit(t *testing.T) {
	large := strings.Repeat("x", 5*1024*1024+17)
	seen := []string{}
	err := jsonrpc.EachLine(strings.NewReader(large+"\nfinal"), func(line []byte) error { seen = append(seen, string(line)); return nil })
	if err != nil || len(seen) != 2 || seen[0] != large || seen[1] != "final" {
		t.Fatalf("large/final frame changed: count=%d error=%v", len(seen), err)
	}
}

func TestFramingReturnsConsumerAndReadFailuresAfterBufferedData(t *testing.T) {
	failure := errors.New("input failure")
	seen := []string{}
	err := jsonrpc.EachLine(&failingReader{data: []byte("first\nlast"), failure: failure}, func(line []byte) error { seen = append(seen, string(line)); return nil })
	if !errors.Is(err, failure) || !reflect.DeepEqual(seen, []string{"first", "last"}) {
		t.Fatalf("read failure lost frames: %q %v", seen, err)
	}
	consumer := errors.New("consumer failure")
	calls := 0
	err = jsonrpc.EachLine(bytes.NewBufferString("one\ntwo\n"), func([]byte) error { calls++; return consumer })
	if !errors.Is(err, consumer) || calls != 1 {
		t.Fatalf("consumer failure ignored: calls=%d error=%v", calls, err)
	}
}

func TestFramingPreservesAllReadlineSeparatorsAcrossReads(t *testing.T) {
	for _, input := range []io.Reader{
		strings.NewReader("first\rsecond\r\rthird\nlast"),
		io.MultiReader(strings.NewReader("first\r"), strings.NewReader("\nsecond\r"), strings.NewReader("\nthird\nlast")),
		&byteReader{data: []byte("first\r\nsecond\rthird\nlast")},
	} {
		got := []string{}
		err := jsonrpc.EachLine(input, func(line []byte) error { got = append(got, string(line)); return nil })
		if err != nil || !reflect.DeepEqual(got, []string{"first", "second", "third", "last"}) {
			t.Fatalf("CR/LF/CRLF frames: %q, %v", got, err)
		}
	}
}

func TestCarriageReturnEmitsBeforeFollowingByteOrEOF(t *testing.T) {
	input, writer := io.Pipe()
	t.Cleanup(func() { _ = input.Close(); _ = writer.Close() })
	frames, done := make(chan string, 2), make(chan error, 1)
	go func() {
		done <- jsonrpc.EachLine(input, func(line []byte) error { frames <- string(line); return nil })
	}()
	for i, chunk := range []string{"first\r", "\nsecond\r"} {
		if _, err := io.WriteString(writer, chunk); err != nil {
			t.Fatal(err)
		}
		select {
		case frame := <-frames:
			if frame != []string{"first", "second"}[i] {
				t.Fatalf("early CR frame: %q", frame)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("CR frame waited for LF or EOF")
		}
	}
	_ = writer.Close()
	select {
	case err := <-done:
		if err != nil || len(frames) != 0 {
			t.Fatalf("CRLF duplicated a frame: %v, extra=%d", err, len(frames))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("framer did not exit on EOF")
	}
}
