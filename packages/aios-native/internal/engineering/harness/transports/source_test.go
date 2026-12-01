package transports

import (
	"bufio"
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"reflect"
	"testing"
	"time"
)

func echoSession(t *testing.T) (*PiSession, <-chan Record) {
	t.Helper()
	s := NewPi(PiOptions{ResponseTimeout: time.Second})
	reader, writer := io.Pipe()
	s.writer = writer
	records := make(chan Record, 20)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer reader.Close()
		scan := bufio.NewScanner(reader)
		for scan.Scan() {
			var r Record
			if text16.Unmarshal(scan.Bytes(), &r) != nil {
				continue
			}
			records <- r
			s.handle(Record{"type": "response", "id": r["id"], "success": true})
		}
	}()
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
		<-done
	})
	return s, records
}
func TestSettledWaitersDoNotConsumeSourceCommandIDs(t *testing.T) {
	s, records := echoSession(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = s.WaitSettled(ctx, time.Second)
	if _, err := s.GetMessages(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := <-records; r["id"] != "aios-1" {
		t.Fatal("settled bookkeeping consumed command counter", r)
	}
}
func TestPromptOmitsFalseOptionalFieldsAndRetainsUtf16(t *testing.T) {
	s, records := echoSession(t)
	message := text16.FromUnits([]uint16{0xd800})
	if _, err := s.Prompt(context.Background(), message, Record{"streamingBehavior": false, "images": nil}); err != nil {
		t.Fatal(err)
	}
	r := <-records
	if _, ok := r["streamingBehavior"]; ok {
		t.Fatal("source false streaming option emitted", r)
	}
	if _, ok := r["images"]; ok {
		t.Fatal("source null image option emitted", r)
	}
	if !reflect.DeepEqual(text16.Units(r["message"].(string)), []uint16{0xd800}) {
		t.Fatal("wire lost lone surrogate", r)
	}
}
func TestFramerCallbackFailuresUseSourceParseErrorChannel(t *testing.T) {
	failures := 0
	f := Framer{Record: func(Record) { panic("fixture callback failure") }, ParseError: func([]byte, error) { failures++ }}
	func() {
		defer func() {
			if v := recover(); v != nil {
				t.Fatal("source callback error escaped frame reader", v)
			}
		}()
		_, _ = f.Write([]byte("{\"type\":\"fixture\"}\n"))
	}()
	if failures != 1 {
		t.Fatal("callback failure not routed through parse-error callback", failures)
	}
}
