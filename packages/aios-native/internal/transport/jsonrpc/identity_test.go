package jsonrpc_test

import (
	"encoding/json"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/jsonrpc"
)

func parsed(t *testing.T, raw string) jsonrpc.ID {
	t.Helper()
	id, ok := jsonrpc.ParseID(json.RawMessage(raw))
	if !ok {
		t.Fatalf("ID rejected: %q", raw)
	}
	return id
}

func TestTypedIdentityMatchesNumericAndUTF16Values(t *testing.T) {
	for _, pair := range [][2]string{
		{"1e0", "1"}, {"-0", "0"}, {"1.0", "1"}, {"9007199254740992", "9007199254740993"},
		{`"\u0061\ud800"`, `"a\uD800"`}, {`"\ud83d\ude00"`, `"😀"`}, {" null ", "null"},
	} {
		if parsed(t, pair[0]) != parsed(t, pair[1]) {
			t.Fatalf("equivalent identity split: %q", pair)
		}
	}
	for _, pair := range [][2]string{{"1", `"1"`}, {"null", `"null"`}, {`"\ud800"`, `"�"`}, {`"\ud800"`, `"\ud801"`}, {`"a\ud800"`, `"a\udc00"`}, {"0", "null"}} {
		if parsed(t, pair[0]) == parsed(t, pair[1]) {
			t.Fatalf("distinct identity collided: %q", pair)
		}
	}
}

func TestParsingRetainsExistingRelayBoundary(t *testing.T) {
	for _, raw := range []string{"", "true", "false", "{}", "[]", `"unterminated`, "+Inf", "NaN", "1e"} {
		if _, ok := jsonrpc.ParseID(json.RawMessage(raw)); ok {
			t.Fatalf("unsupported ID accepted: %q", raw)
		}
	}
	// These are the relay's existing direct-parser results. Envelope JSON
	// validation is a separate caller responsibility and is not rewritten here.
	for _, pair := range [][2]string{{"1e999", "1e1000"}, {"-1e999", "-Inf"}, {"1e-999", "-0"}, {"0x1p0", "1"}} {
		if parsed(t, pair[0]) != parsed(t, pair[1]) {
			t.Fatalf("numeric boundary changed: %q", pair)
		}
	}
	raw := json.RawMessage(" \n\"\\u0061\\ud800\" \r")
	before := string(raw)
	if _, ok := jsonrpc.ParseID(raw); !ok || string(raw) != before {
		t.Fatal("parsing modified original response token")
	}
}
