// Permanent destination: tests/sdk/recovery_assertions_test.go.
// Assertion helper: parent must bind it to a real Host + real filesystem + external Rex.
// No fake StatePort/transition, no skip, no deliberate failing implementation stub.
package workflowsdk_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
)

// AssertProjectionRecovery uses public SDK and observable authoritative/projection reads.
// Fixture assembly must obtain id from actual durable transaction data after a real
// publication fault. Callbacks read actual records; they must not model workflow semantics.
func AssertProjectionRecovery(t *testing.T, host *workflow.Host, id workflow.TransactionID,
	readAuthority func() json.RawMessage, assertProjection func(*testing.T)) {
	t.Helper()
	compact := func(raw json.RawMessage) []byte {
		var value bytes.Buffer
		if err := json.Compact(&value, raw); err != nil {
			t.Fatal(err)
		}
		return value.Bytes()
	}
	before := compact(readAuthority())
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		_, err := host.RecoverProjection(ctx, id)
		cancel()
		if err != nil {
			t.Fatalf("projection-only recovery: %v", err)
		}
		if after := compact(readAuthority()); !bytes.Equal(after, before) {
			t.Fatalf("projection retry changed authoritative Command/token/history: before=%s after=%s", before, after)
		}
		assertProjection(t) // actual typed artifact exists, original plan note occurs once
	}
}
