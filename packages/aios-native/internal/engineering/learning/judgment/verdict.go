package judgment

import (
	"fmt"
	"math"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func ResolveFloors(act, confirm Value, risk string) (Value, error) {
	lift := 0.0
	switch risk {
	case "read-only":
	case "guarded":
		lift = .05
	case "destructive":
		lift = .15
	default:
		return Value{}, c.Fail("unknown-risk-class", fmt.Sprintf("unknown risk class %q (expected one of read-only, guarded, destructive)", risk))
	}
	effective := c.Clamp(act.Number()+lift, 0, 1)
	confirmFloor := math.Min(confirm.Number(), effective)
	return c.O("effectiveActFloor", effective, "effectiveConfirmFloor", confirmFloor, "riskClass", risk, "lift", lift), nil
}
func Verdict(answer, act, confirm Value, risk string) (Value, error) {
	if !answer.Truthy() || (answer.Kind != p.ObjectKind && answer.Kind != p.ArrayKind) {
		return Value{}, c.Fail("invalid-answer", "judgeVerdict requires an answer object")
	}
	floors, e := ResolveFloors(act, confirm, risk)
	if e != nil {
		return Value{}, e
	}
	kind := "confidence"
	if answer.Get("type").Text == "noul" {
		kind = "noul"
	}
	signal := answer.Get(kind)
	if !c.Finite(signal) {
		return Value{}, c.Fail("invalid-answer", fmt.Sprintf("answer of type \"%s\" has no usable %s", answer.Get("type").String(), kind))
	}
	decision := "confirm"
	reason := fmt.Sprintf("%s %s is between confirmFloor %s and actFloor %s; ask a human", kind, c.Fixed(signal.Num, 3), c.Fixed(floors.Get("effectiveConfirmFloor").Num, 3), c.Fixed(floors.Get("effectiveActFloor").Num, 3))
	if signal.Num >= floors.Get("effectiveActFloor").Num {
		decision = "act"
		reason = fmt.Sprintf("%s %s >= actFloor %s (%s)", kind, c.Fixed(signal.Num, 3), c.Fixed(floors.Get("effectiveActFloor").Num, 3), risk)
	} else if signal.Num < floors.Get("effectiveConfirmFloor").Num {
		decision = "abort"
		reason = fmt.Sprintf("%s %s < confirmFloor %s; do not act", kind, c.Fixed(signal.Num, 3), c.Fixed(floors.Get("effectiveConfirmFloor").Num, 3))
	}
	return c.Spread(floors, c.O("signal", signal, "signalKind", kind, "answer", answer, "verdict", decision, "reason", reason)), nil
}
func RenderVerdictLine(id string, v Value, model, requestID Value) string {
	result := "  " + id + ": " + upper(v.Get("verdict").Text) + " (" + v.Get("reason").Text + ")"
	if model.Truthy() {
		result += " model=" + model.String()
	}
	if requestID.Truthy() {
		result += " request=" + requestID.String()
	}
	return result + "\n"
}
func upper(s string) string {
	switch s {
	case "act":
		return "ACT"
	case "confirm":
		return "CONFIRM"
	case "abort":
		return "ABORT"
	}
	return s
}
