// Package jsonrpc owns shared newline framing and typed JSON-RPC identity.
package jsonrpc

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strconv"
)

// ID is an opaque, comparable pending-request key. Response IDs retain their
// original RawMessage; this key only supplies numeric/string value equality.
type ID struct {
	kind   byte
	text   string
	number float64
}

// IsFinite reports whether a successfully parsed identity has a finite numeric
// value. String and null identities are finite; relay range handling stays local.
func (id ID) IsFinite() bool { return id.kind != 'd' || !math.IsInf(id.number, 0) }

// ParseID preserves the relay's numeric parsing boundary, including range
// results. Numbers compare by value (-0 equals 0), strings by decoded UTF-8,
// and null occupies its own identity class. Missing/unsupported IDs return false.
func ParseID(raw json.RawMessage) (ID, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ID{}, false
	}
	if bytes.Equal(raw, []byte("null")) {
		return ID{kind: 'n'}, true
	}
	if raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) == nil {
			return ID{kind: 's', text: text}, true
		}
		return ID{}, false
	}
	if raw[0] == '-' || raw[0] >= '0' && raw[0] <= '9' {
		number, err := strconv.ParseFloat(string(raw), 64)
		if err == nil || errors.Is(err, strconv.ErrRange) {
			return ID{kind: 'd', number: number}, true
		}
	}
	return ID{}, false
}
