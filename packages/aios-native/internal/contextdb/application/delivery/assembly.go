package delivery

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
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
func category(decisions []map[string]any, name string) []map[string]any {
	out := []map[string]any{}
	for _, d := range decisions {
		if str(d["category"]) == name {
			out = append(out, d)
		}
	}
	return out
}
func project(items []any, sources map[string]source, budget int) map[string]any {
	if budget < 0 {
		budget = 0
	}
	used, count := 0, 0
	decisions := []map[string]any{}
	for index, rawItem := range items {
		item, _ := rawItem.(map[string]any)
		ref := normalizeRef(str(item["ref"]))
		id := ref
		if id == "" {
			id = "item-" + strconv.Itoa(index+1)
		}
		source := sources[ref]
		required := boolVal(item["required"])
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
				d["ref"] = ref
			}
			decisions = append(decisions, d)
			continue
		}
		separator := 0
		if count > 0 {
			separator = 2
		}
		cost := func(rep string) int { return unitLen(render(source, rep)) + separator }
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
		decisions = append(decisions, obj("id", id, "category", classification, "representation", representation, "reason", reason, "required", required, "hardConstraint", required, "budgetOverflow", overflow, "chargedUnits", charged, "ref", ref, "sourceHash", source.hash))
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
	if base.packet == nil {
		return out, nil
	}
	packetItems := array(base.packet["items"])
	sources := []source{}
	byRef := map[string]source{}
	for _, rawItem := range packetItems {
		item, _ := rawItem.(map[string]any)
		source, err := readSource(ctx, r.Root, str(item["ref"]), strings.ToLower(trim(item["sourceHash"])), true)
		if err != nil {
			return out, err
		}
		sources = append(sources, source)
		byRef[source.ref] = source
	}
	projection := project(packetItems, byRef, r.Budget)
	byProjection := map[string]map[string]any{}
	for _, rawDecision := range array(projection["decisions"]) {
		if d, ok := rawDecision.(map[string]any); ok {
			byProjection[normalizeRef(str(d["ref"]))] = d
		}
	}
	decisions := []map[string]any{}
	summary := obj("required", 0, "read", 0, "unread", 0, "missing", 0)
	for _, rawItem := range packetItems {
		item, _ := rawItem.(map[string]any)
		ref := normalizeRef(str(item["ref"]))
		source := byRef[ref]
		projected, found := byProjection[ref]
		required := boolVal(item["required"])
		var decision map[string]any
		if !source.exists || !found {
			reason := source.reason
			if reason == "" {
				reason = "missing_source"
			}
			decision = obj("ref", ref, "required", required, "read", false, "category", "excluded", "representation", "none", "reason", reason)
			if source.hash != "" {
				decision["sourceHash"] = source.hash
			}
			decision["evidenceSource"] = "none"
		} else {
			decision = cloneMap(projected)
			decision["ref"] = ref
			decision["required"] = required
			decision["read"] = true
			decision["evidenceSource"] = "orchestrator_assembler"
		}
		decisions = append(decisions, decision)
		if required {
			increment(summary, "required")
			if boolVal(decision["read"]) {
				increment(summary, "read")
			} else {
				switch str(decision["reason"]) {
				case "required_context_unread":
					increment(summary, "unread")
				case "missing_source", "invalid_ref", "unreadable_source", "binary_source", "source_changed_before_delivery":
					increment(summary, "missing")
				}
			}
		}
	}
	generated := s.timestamp()
	reads := []map[string]any{}
	metadata := []map[string]any{}
	redactions := []string{}
	blocks := []string{}
	for _, source := range sources {
		metadata = append(metadata, source.metadata())
		if source.exists {
			reads = append(reads, obj("ref", source.ref, "sourceHash", source.hash, "reader", "orchestrator_assembler", "readAt", generated))
			for _, text := range []string{source.content, source.excerpt} {
				if text != "" {
					redactions = append(redactions, text)
				}
			}
		}
	}
	for _, decision := range decisions {
		if boolVal(decision["read"]) {
			source, ok := byRef[str(decision["ref"])]
			if ok {
				if text := render(source, str(decision["representation"])); text != "" {
					blocks = append(blocks, text)
				}
			}
		}
	}
	text := strings.Join(blocks, "\n\n")
	assembly := obj("evidenceSource", "orchestrator_assembler", "evidenceTrust", "process_local_delivery_observation", "brokerVerified", false, "deliveredAt", generated, "budget", projection["budget"], "projectionDecisionDigest", projection["decisionDigest"], "deliveryUnits", unitLen(text), "deliveryDigest", files.SHA256(text))
	base.packet["generatedAt"] = generated
	base.packet["assembly"] = assembly
	decisionDigest := digest(obj("mode", base.packet["mode"], "contextRevision", base.packet["contextRevision"], "sourceManifestHash", base.packet["sourceManifestHash"], "decisions", decisions, "summary", summary, "reads", reads, "assembly", assembly))
	receipt := base.receipt
	receipt["generatedAt"] = generated
	receipt["receiptId"] = "context-receipt:" + decisionDigest[:24]
	receipt["decisionDigest"] = decisionDigest
	receipt["summary"] = summary
	receipt["decisions"] = decisions
	receipt["reads"] = reads
	for _, name := range []string{"included", "degraded", "excluded"} {
		receipt[name] = category(decisions, name)
	}
	receipt["evidenceBoundary"] = obj("readEvidenceSource", "orchestrator_assembler", "brokerVerified", false, "callerAssertionsAccepted", false)
	receipt["assembly"] = assembly
	if r.Persist {
		if err := persistValue(base.packetPath, base.packet); err != nil {
			return out, err
		}
		if err := persistValue(base.receiptPath, receipt); err != nil {
			return out, err
		}
	}
	preflight, err := s.preflight(ctx, r.Root, base.packet, receipt, base.task["targets"])
	if err != nil {
		return out, err
	}
	fullAssembly := cloneMap(assembly)
	fullAssembly["projection"] = projection
	fullAssembly["sources"] = metadata
	fullAssembly["redactionTexts"] = redactions
	fullAssembly["contextText"] = text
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
	if out.Assembly, err = raw(fullAssembly); err != nil {
		return out, err
	}
	out.Preflight, err = raw(preflight)
	return out, err
}
