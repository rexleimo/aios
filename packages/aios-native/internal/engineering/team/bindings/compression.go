package bindings

import (
	"context"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/hooks"
)

// OuterCompression connects source L3 hooks to the canonical interception owner.
// Execution's nested managed turn retains its own L2 compression adapter.
type OuterCompression struct{ CWD string }

var _ turn.CompressionPort = OuterCompression{}

func validateOuter(in turn.CompressionRequest) error {
	if in.Agent != "aios-groupchat" && in.Agent != "aios-harness" {
		return fmt.Errorf("unsupported outer compression host: %s", in.Agent)
	}
	if in.Event != "pre_send" && in.Event != "post_receive" {
		return fmt.Errorf("unsupported outer compression event: %s", in.Event)
	}
	return nil
}
func (h OuterCompression) Compress(ctx context.Context, in turn.CompressionRequest) (turn.CompressionResult, error) {
	if err := validateOuter(in); err != nil {
		return turn.CompressionResult{}, err
	}
	return (hooks.Native{Level: "L3", CWD: h.CWD}).Compress(ctx, in)
}
func (h OuterCompression) RecordUncontrolled(ctx context.Context, in turn.CompressionRequest, cause error) error {
	return (hooks.Native{Level: "L3", CWD: h.CWD}).RecordUncontrolled(ctx, in, cause)
}
