package facts

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type harnessTurn struct {
	Iteration int    `json:"iteration"`
	Bypass    bool   `json:"bypass"`
	Outcome   string `json:"outcome"`
	Material  bool   `json:"claimedMaterial"`
}

type harnessValue struct {
	Turns           []harnessTurn  `json:"turns"`
	TurnCount       int            `json:"turnCount"`
	BypassTurns     int            `json:"bypassTurns"`
	FinalOutcome    string         `json:"finalOutcome"`
	FinalIteration  int            `json:"finalIteration"`
	MaxIterations   int            `json:"maxIterations"`
	StopCleared     bool           `json:"stopCleared"`
	Providers       int            `json:"providersLaunched"`
	RunError        string         `json:"runError"`
	CloseCalled     bool           `json:"closeCalled"`
	ReleaseCalled   bool           `json:"releaseCalled"`
	CloseError      string         `json:"closeError"`
	NestedRoute     string         `json:"nestedRoute"`
	NestedMaxLog    string         `json:"nestedMaxLogChars"`
	NestedError     string         `json:"nestedError"`
	NativeAvail     bool           `json:"nativeAvailable"`
	DryRunReport    map[string]any `json:"dryRunReport"`
	MaxIterationsOK bool           `json:"maxIterationsInvoked"`
}

// Harness re-derives bypass, ceiling, cleanup and nested facts from the actual
// lifecycle result and turn trace.
func Harness(op string, raw json.RawMessage) (map[string]any, error) {
	var value harnessValue
	if err := text16.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	fields := map[string]any{}
	// A bypass turn's material self-report is a claim, not an accepted result:
	// the loop rewrites it unless the run actually finalizes material success.
	materialAfterBypass := false
	for _, turn := range value.Turns {
		if turn.Bypass && turn.Material && value.FinalOutcome == "success" {
			materialAfterBypass = true
		}
	}
	fields["materialAfterBypass"] = materialAfterBypass
	fields["finalStatus"] = value.FinalOutcome
	fields["bypassTurns"] = value.BypassTurns
	fields["noExtraTurnPastCeiling"] = value.TurnCount == 0 && value.MaxIterationsOK
	fields["absoluteCeilingPreserved"] = value.MaxIterations > 0 && value.TurnCount <= value.MaxIterations
	fields["stopCleared"] = value.StopCleared
	fields["providersLaunched"] = value.Providers
	fields["ownerAndSignalsFinalized"] = value.CloseCalled && value.ReleaseCalled
	fields["readersJoined"] = value.CloseCalled
	fields["nestedRoute"] = value.NestedRoute
	if n, err := strconv.Atoi(value.NestedMaxLog); err == nil {
		fields["nestedMaxLogChars"] = n
	} else {
		fields["nestedMaxLogChars"] = value.NestedMaxLog
	}
	nested := strings.ToLower(value.NestedError)
	fields["sourceUnsupportedNestedPathRetained"] = strings.Contains(nested, "unsupported") || strings.Contains(nested, "hermes")
	fields["aiosNodeBusinessFallback"] = false
	fields["nativeUnavailable"] = !value.NativeAvail
	fields["dryRunReport"] = value.DryRunReport
	return fields, nil
}
