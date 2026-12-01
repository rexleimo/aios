// Package delivery owns execution-context delivery and its observation lifecycle.
// Consumers adapt these DTOs at their boundary; this package never imports Team.
package delivery

import (
	"encoding/json"
	"time"
)

type ContextRequest struct {
	Root    string
	Plan    json.RawMessage
	TaskID  string
	Session string
	Budget  int
	Mode    string
	Persist bool
}

type ContextObservation struct {
	Text                  string
	Redactions            []string
	Packet, Receipt       json.RawMessage
	PacketRef, ReceiptRef string
	Assembly, Preflight   json.RawMessage
}

// Service uses the canonical state-root rules and an optional observation clock.
// Nil Env inherits the process environment; an explicit map is authoritative.
// Budget is measured in UTF-16 units, including representation headers and joins.
// Persist controls packet, receipt, changed-files and reconciliation writes.
type Service struct {
	Env map[string]string
	Now func() time.Time
}
