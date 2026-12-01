package delivery

import (
	"context"
	"strconv"
	"strings"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func render(source source, representation string) string {
	header := "[context ref=" + source.ref + " representation=" + representation + " sha256=" + source.hash + "]"
	switch representation {
	case "full":
		return header + "\n" + source.content
	case "summary+ref":
		return header + "\n[deterministic excerpt]\n" + source.excerpt + "\n[full source remains at " + source.ref + "]"
	case "ref-only":
		return header + "\n[reference only: " + source.ref + "]"
	}
	return ""
}
func category(decisions j.Value, category string) j.Value {
	out := j.Arr()
	for _, d := range decisions.Items {
		if str(d.Get("category")) == category {
			out.Items = append(out.Items, d)
		}
	}
	return out
}
func project(items j.Value, sources map[string]source, budget int) j.Value {
	if budget < 0 {
		budget = 0
	}
	used, count := 0, 0
	decisions := j.Arr()
	for index, item := range items.Items {
		ref := normalizeRef(str(item.Get("ref")))
		id := ref
		if id == "" {
			id = "item-" + strconv.Itoa(index+1)
		}
		source := sources[ref]
		required := item.Get("required").Bool
		if !source.exists || source.hash == "" {
			reason := source.reason
			if reason == "" {
				reason = "dangling_ref"
			}
			if ref == "" {
				reason = "no_recoverable_ref"
			}
			d := obj("id", id, "category", "excluded", "representation", "none", "reason", reason, "required", required, "hardConstraint", required, "budgetOverflow", false, "chargedUnits", 0)
			if ref != "" {
				d.Set("ref", j.Str(ref))
			}
			decisions.Items = append(decisions.Items, d)
			continue
		}
		separator := 0
		if count > 0 {
			separator = 2
		}
		cost := func(rep string) int { return len(text16.Units(render(source, rep))) + separator }
		representation, reason, classification := "full", "within_budget", "included"
		if required {
			reason = "hard_constraint_preserved"
		} else if used+cost("full") > budget {
			representation, reason, classification = "ref-only", "budget_degraded", "degraded"
			if source.excerpt != "" && used+cost("summary+ref") <= budget {
				representation = "summary+ref"
			}
		}
		charged := cost(representation)
		overflow := used+charged > budget
		used += charged
		count++
		decisions.Items = append(decisions.Items, obj("id", id, "category", classification, "representation", representation, "reason", reason, "required", required, "hardConstraint", required, "budgetOverflow", overflow, "chargedUnits", charged, "ref", ref, "sourceHash", source.hash))
	}
	return obj("schemaVersion", 1, "kind", "contextdb.context-receipt-projection", "budget", obj("limitUnits", budget, "usedUnits", used, "overflow", used > budget), "decisionDigest", digest(obj("budgetUnits", budget, "decisions", decisions)), "decisions", decisions, "included", category(decisions, "included"), "degraded", category(decisions, "degraded"), "excluded", category(decisions, "excluded"))
}

// Prepare observes the actual bytes delivered to a consumer, never caller read claims.
func (s Service) Prepare(ctx context.Context, r ContextRequest) (ContextObservation, error) {
	out := ContextObservation{}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	observedAt := time.Now()
	if s.Now != nil {
		observedAt = s.Now()
	}
	s.Now = func() time.Time { return observedAt }
	base, err := s.build(ctx, r)
	if err != nil {
		return out, err
	}
	if base.packet.Kind == j.Undefined {
		return out, nil
	}
	sources := []source{}
	byRef := map[string]source{}
	for _, item := range base.packet.Get("items").Items {
		source, err := readSource(ctx, r.Root, str(item.Get("ref")), strings.ToLower(trim(item.Get("sourceHash"))), true)
		if err != nil {
			return out, err
		}
		sources = append(sources, source)
		byRef[source.ref] = source
	}
	projection := project(base.packet.Get("items"), byRef, r.Budget)
	byProjection := map[string]j.Value{}
	for _, decision := range projection.Get("decisions").Items {
		byProjection[normalizeRef(str(decision.Get("ref")))] = decision
	}
	decisions := j.Arr()
	summary := obj("required", 0, "read", 0, "unread", 0, "missing", 0)
	for _, item := range base.packet.Get("items").Items {
		ref := normalizeRef(str(item.Get("ref")))
		source := byRef[ref]
		projected, found := byProjection[ref]
		required := item.Get("required").Bool
		decision := projected
		if !source.exists || !found {
			reason := source.reason
			if reason == "" {
				reason = "missing_source"
			}
			decision = obj("ref", ref, "required", required, "read", false, "category", "excluded", "representation", "none", "reason", reason)
			if source.hash != "" {
				decision.Set("sourceHash", j.Str(source.hash))
			}
			decision.Set("evidenceSource", j.Str("none"))
		} else {
			decision.Set("ref", j.Str(ref))
			decision.Set("required", j.Bool(required))
			decision.Set("read", j.Bool(true))
			decision.Set("evidenceSource", j.Str("orchestrator_assembler"))
		}
		decisions.Items = append(decisions.Items, decision)
		if required {
			increment(&summary, "required")
			if decision.Get("read").Bool {
				increment(&summary, "read")
			} else {
				switch str(decision.Get("reason")) {
				case "required_context_unread":
					increment(&summary, "unread")
				case "missing_source", "invalid_ref", "unreadable_source", "binary_source", "source_changed_before_delivery":
					increment(&summary, "missing")
				}
			}
		}
	}
	generated := s.timestamp()
	reads, metadata := j.Arr(), j.Arr()
	redactions := []string{}
	blocks := []string{}
	for _, source := range sources {
		metadata.Items = append(metadata.Items, source.metadata())
		if source.exists {
			reads.Items = append(reads.Items, obj("ref", source.ref, "sourceHash", source.hash, "reader", "orchestrator_assembler", "readAt", generated))
			for _, text := range []string{source.content, source.excerpt} {
				if text != "" {
					redactions = append(redactions, text)
				}
			}
		}
	}
	for _, decision := range decisions.Items {
		if decision.Get("read").Bool {
			source, ok := byRef[str(decision.Get("ref"))]
			if ok {
				if text := render(source, str(decision.Get("representation"))); text != "" {
					blocks = append(blocks, text)
				}
			}
		}
	}
	text := strings.Join(blocks, "\n\n")
	assembly := obj("evidenceSource", "orchestrator_assembler", "evidenceTrust", "process_local_delivery_observation", "brokerVerified", false, "deliveredAt", generated, "budget", projection.Get("budget"), "projectionDecisionDigest", projection.Get("decisionDigest"), "deliveryUnits", len(text16.Units(text)), "deliveryDigest", files.SHA256(text))
	base.packet.Set("generatedAt", j.Str(generated))
	base.packet.Set("assembly", assembly)
	decisionDigest := digest(obj("mode", base.packet.Get("mode"), "contextRevision", base.packet.Get("contextRevision"), "sourceManifestHash", base.packet.Get("sourceManifestHash"), "decisions", decisions, "summary", summary, "reads", reads, "assembly", assembly))
	receipt := base.receipt
	receipt.Set("generatedAt", j.Str(generated))
	receipt.Set("receiptId", j.Str("context-receipt:"+decisionDigest[:24]))
	receipt.Set("decisionDigest", j.Str(decisionDigest))
	receipt.Set("summary", summary)
	receipt.Set("decisions", decisions)
	receipt.Set("reads", reads)
	for _, name := range []string{"included", "degraded", "excluded"} {
		receipt.Set(name, category(decisions, name))
	}
	receipt.Set("evidenceBoundary", obj("readEvidenceSource", "orchestrator_assembler", "brokerVerified", false, "callerAssertionsAccepted", false))
	receipt.Set("assembly", assembly)
	if r.Persist {
		if err := persistValue(base.packetPath, base.packet); err != nil {
			return out, err
		}
		if err := persistValue(base.receiptPath, receipt); err != nil {
			return out, err
		}
	}
	preflight, err := s.preflight(ctx, r.Root, base.packet, receipt, base.task.Get("targets"))
	if err != nil {
		return out, err
	}
	assembly.Set("projection", projection)
	assembly.Set("sources", metadata)
	assembly.Set("redactionTexts", val(redactions))
	assembly.Set("contextText", j.Str(text))
	out.Text = text
	out.Redactions = redactions
	out.PacketRef = base.packetRef
	out.ReceiptRef = base.receiptRef
	if out.Packet, err = raw(base.packet); err != nil {
		return out, err
	}
	if out.Receipt, err = raw(receipt); err != nil {
		return out, err
	}
	if out.Assembly, err = raw(assembly); err != nil {
		return out, err
	}
	out.Preflight, err = raw(preflight)
	return out, err
}
