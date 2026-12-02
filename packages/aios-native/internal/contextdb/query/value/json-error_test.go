package value_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
)

func TestJSONErrorReturnsGoEncodingJSONError(t *testing.T) {
	cases := []string{
		"",
		"{bad",
		`{"a":1,wrong:2}`,
		`{"active":"file",}`,
		`[1,]`,
		`{"a":"\q"}`,
		`{"a":undefined}`,
	}
	for _, raw := range cases {
		var parsed any
		err := json.Unmarshal([]byte(raw), &parsed)
		if err == nil {
			t.Fatalf("expected JSON parse error for %q", raw)
		}
		if got := value.JSONError([]byte(raw), err); got != err.Error() {
			t.Fatalf("raw=%q: got %q, want %q", raw, got, err.Error())
		}
	}
}

func TestJSONErrorPreservesNonSyntaxErrors(t *testing.T) {
	err := errors.New("independent non-syntax failure")
	if got := value.JSONError([]byte(`{}`), err); got != err.Error() {
		t.Fatal(got)
	}
	if got := value.JSONError([]byte(`{}`), nil); got != "" {
		t.Fatalf("expected empty string for nil error, got %q", got)
	}
}
