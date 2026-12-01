package state

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"testing"
)

type historicalFields struct{}

func (historicalFields) PriorRun(context.Context, string) (journal.RunProof, error) {
	return journal.RunProof{Nonce: "copied-nonce", CreationID: "stored-identity", BootID: "old-boot", Owned: true, TreeGone: true, ReadersJoined: true, InputJoined: true, WaitersJoined: true}, nil
}
func TestHistoricalCompleteFieldsCannotAuthorizeReplay(t *testing.T) {
	if err := GuardReplay(context.Background(), historicalFields{}, "stored-artifact.json"); err == nil {
		t.Fatal("stored identity and true fields became cleanup authority without an actual retained owner join")
	}
}
