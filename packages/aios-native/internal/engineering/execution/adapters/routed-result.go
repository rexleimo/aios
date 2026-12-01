package adapters

import (
	"encoding/json"
	"errors"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	wf "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// MapRouteResult serializes the actual inward public response supplied by the
// composition root. Team supplies RouteResponse.Report; Harness supplies its
// complete RouteResponse.Result. It performs no execution, ingestion or inference.
func MapRouteResult(output, protocol string, exit int, value any, cause error) (turn.RouteResult, error) {
	result := turn.RouteResult{Output: output, ProtocolOutput: protocol, ExitCode: exit}
	if value != nil {
		var raw json.RawMessage
		var err error
		if raw, err = text16.Marshal(value); err != nil {
			cause = errors.Join(cause, err)
		} else {
			result.Result = raw
		}
	}
	return result, publicationFailure(cause)
}

// Preserve the original canonical error through Unwrap. Recovery identity is
// projected only from PublicationError, never from report fields or prose.
func publicationFailure(cause error) error {
	var existing *turn.RecoveryError
	if errors.As(cause, &existing) {
		return cause
	}
	var failure *wf.PublicationError
	if errors.As(cause, &failure) {
		return &turn.RecoveryError{TransactionID: failure.TransactionID, Cause: cause}
	}
	return cause
}
