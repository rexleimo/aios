// Permanent destination: tests/sdk/provider_assertions_test.go.
// Called by admitted actual-Host/real-IO fixtures; not standalone execution coverage.
package workflowsdk_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
)

// AssertRejectedOrMissingEnvelope compares actual authority for rejected reports
// or Skill output without an envelope. Valid non-pass Agent reports are excluded:
// source persists their raw artifact and may accept scope evidence/rotate a token.
// readAcceptanceState covers actual Command/token/history and accepted projections;
// it deliberately distinguishes a source-permitted raw Agent report artifact.
func AssertRejectedOrMissingEnvelope(t *testing.T, host *workflow.Host,
	completion workflow.ProviderCompletion, wantError bool,
	readAcceptanceState func() []byte) {
	t.Helper()
	before := append([]byte(nil), readAcceptanceState()...)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := host.Ingest(ctx, completion)
	if wantError && err == nil {
		t.Fatal("malformed/identity-mismatched Provider report was not refused")
	}
	if after := readAcceptanceState(); !bytes.Equal(before, after) {
		t.Fatalf("unaccepted Provider report changed real authority/projection: before=%s after=%s", before, after)
	}
}
