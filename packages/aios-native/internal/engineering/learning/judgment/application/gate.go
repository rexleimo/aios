// Judgment returns proposals only; independent Rex remains the sole owner of
// evidence admission and advancement.
package application

import (
	"context"
	"fmt"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

const StageQuestionID = "verifiable_evidence"

func StageQuestions() c.Value {
	return c.O(StageQuestionID, c.O("type", "noul", "instructions", c.A("Decide whether the evidence below demonstrates verifiable completion of the work claimed for this stage.", "Judge only what the evidence shows; do not assume unstated work happened.", "Answer false when the references would not let a reviewer reproduce or read the result."), "criteria", c.O("true", "The evidence contains concrete, independently checkable references (artifact paths, commands with their output, diffs, or logs) that demonstrate the claimed work.", "false", "The evidence is absent, only restates intent or a plan, contradicts itself, or cannot be checked by a reviewer without trusting the author.")))
}
func Precheck(envelope c.Value) c.Value {
	evidence := envelope.Get("evidence")
	if evidence.Kind != p.ArrayKind || len(evidence.Items) == 0 {
		return c.O("ok", false, "reason", "envelope carries no evidence items")
	}
	count := 0
	for _, item := range evidence.Items {
		refs := item.Get("refs")
		if refs.Kind != p.ArrayKind {
			continue
		}
		for _, ref := range refs.Items {
			if d.Trim(p.First(ref, c.V("")).String()) != "" {
				count++
				break
			}
		}
	}
	if count == 0 {
		return c.O("ok", false, "reason", "no evidence item carries a usable ref")
	}
	return c.O("ok", true, "reason", "", "evidenceCount", len(evidence.Items), "referencedCount", count)
}

type GateInput struct {
	Ask               d.AskInput
	Command, Envelope c.Value
	Risk, OnError     string
	ParseEnvelope     func() (c.Value, error)
	LoadCommand       func() (c.Value, error)
}

func EvaluateGate(ctx context.Context, in GateInput) (c.Value, error) {
	loaded := in.Ask.Config
	if !loaded.Truthy() {
		snap := d.ReadConfig(in.Ask.Options)
		loaded = snap.Config
		if in.Ask.Options.ConfigPath == "" {
			in.Ask.Options.ConfigPath = snap.Path
		}
	}
	in.Ask.Config = loaded
	availability, e := d.Availability(in.Ask.Vendor, loaded, in.Ask.Options)
	if e != nil {
		return c.Value{}, e
	}
	result := func(decision, gate, reason string, judgment, precheck c.Value) c.Value {
		return c.O("decision", decision, "gate", gate, "reason", reason, "judgment", judgment, "availability", availability, "precheck", precheck)
	}
	null := c.V(nil)
	if !availability.Get("available").Bool {
		return result("advance", "disabled", d.DescribeAvailability(availability), null, null), nil
	}
	if in.LoadCommand != nil {
		in.Command, e = in.LoadCommand()
		if e != nil {
			return result("advance", "unavailable", fmt.Sprintf("could not parse the evidence envelope (%s); leaving the existing path in charge", e), null, null), nil
		}
	}
	envelope := in.Envelope
	if !envelope.Truthy() && in.ParseEnvelope != nil {
		envelope, e = in.ParseEnvelope()
		if e != nil {
			return result("advance", "unavailable", fmt.Sprintf("could not parse the evidence envelope (%s); leaving the existing path in charge", e), null, null), nil
		}
	}
	if !envelope.Truthy() {
		return result("advance", "no-envelope", "no structured evidence envelope in the provider output; the existing missing-envelope path decides", null, null), nil
	}
	precheck := Precheck(envelope)
	if !precheck.Get("ok").Bool {
		return result("hold", "precheck", "held before spending a call: "+precheck.Get("reason").Text, null, precheck), nil
	}
	evidence := c.A()
	for _, item := range envelope.Get("evidence").Items {
		kind := item.Get("kind")
		if kind.Nullish() {
			kind = null
		}
		evidence.Items = append(evidence.Items, c.O("kind", kind, "refs", p.Coalesce(item.Get("refs"), c.A())))
	}
	in.Ask.State = c.V(c.Stringify(c.O("capability", p.First(in.Command.Get("capabilityId"), null), "stage", p.First(in.Command.Get("stageId"), null), "provider", p.First(in.Command.Get("provider").Get("id"), null), "evidence", evidence), 0))
	in.Ask.Questions = StageQuestions()
	answer, e := d.Ask(ctx, in.Ask)
	if e != nil {
		return c.Value{}, e
	}
	if !answer.Get("ok").Bool {
		policy := in.OnError
		if policy == "" {
			policy = availability.Get("vendorConfig").Get("onJudgmentError").Text
		}
		if policy == "" {
			policy = "hold"
		}
		decision := "hold"
		if policy == "allow" {
			decision = "advance"
		}
		proposal := c.O("ok", false, "reason", answer.Get("reason"), "message", answer.Get("message"), "requestId", p.First(answer.Get("requestId"), null))
		return result(decision, "judgment-unavailable", fmt.Sprintf("judgment client refused the call (%s: %s); onJudgmentError=%s", answer.Get("reason").String(), answer.Get("message").String(), policy), proposal, precheck), nil
	}
	vc := availability.Get("vendorConfig")
	risk := in.Risk
	if risk == "" {
		risk = "guarded"
	}
	v, e := d.Verdict(answer.Get("answers").Get(StageQuestionID), vc.Get("actFloor"), vc.Get("confirmFloor"), risk)
	if e != nil {
		return c.Value{}, e
	}
	decision := "hold"
	if v.Get("verdict").Text == "act" {
		decision = "advance"
	}
	proposal := c.O("ok", true, "questionId", StageQuestionID, "verdict", v.Get("verdict"), "signal", v.Get("signal"), "signalKind", v.Get("signalKind"), "answer", v.Get("answer"), "model", answer.Get("model"), "requestId", answer.Get("requestId"), "usage", answer.Get("usage"), "disposition", "proposal-not-fact")
	return result(decision, "judgment", v.Get("reason").Text, proposal, precheck), nil
}
