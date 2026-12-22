package canonical

// Struct field order is the source constructor's JSON order, not a new encoder.
func storedDocument(e Event) any {
	provenance := ProvenanceDocument(e["provenance"])
	legacy := e["legacy"]
	if fields, ok := legacy.(Event); ok && len(fields) == 2 && fields["sessionId"] != nil && fields["seq"] != nil {
		legacy = struct {
			SessionID any `json:"sessionId"`
			Seq       any `json:"seq"`
		}{fields["sessionId"], fields["seq"]}
	}
	return struct {
		SchemaVersion   any `json:"schemaVersion"`
		EventID         any `json:"eventId"`
		Storage         any `json:"storage"`
		Space           any `json:"space"`
		SpaceKey        any `json:"spaceKey"`
		Seq             any `json:"seq"`
		TS              any `json:"ts"`
		Role            any `json:"role"`
		Kind            any `json:"kind"`
		Text            any `json:"text"`
		Refs            any `json:"refs"`
		Scope           any `json:"scope"`
		Agent           any `json:"agent"`
		ClaimStatus     any `json:"claimStatus"`
		TrustClass      any `json:"trustClass"`
		Redactions      any `json:"redactions,omitempty"`
		Provenance      any `json:"provenance"`
		Entities        any `json:"entities,omitempty"`
		Confidence      any `json:"confidence,omitempty"`
		EvidenceRef     any `json:"evidenceRef,omitempty"`
		PromotionOf     any `json:"promotionOf,omitempty"`
		ValidAt         any `json:"validAt"`
		Supersedes      any `json:"supersedes,omitempty"`
		SupersedeDenied any `json:"supersedeDenied,omitempty"`
		Turn            any `json:"turn,omitempty"`
		Legacy          any `json:"legacy,omitempty"`
	}{e["schemaVersion"], e["eventId"], e["storage"], e["space"], e["spaceKey"], e["seq"], e["ts"], e["role"], e["kind"], e["text"], e["refs"], e["scope"], e["agent"], e["claimStatus"], e["trustClass"], e["redactions"], provenance, e["entities"], e["confidence"], e["evidenceRef"], e["promotionOf"], e["validAt"], e["supersedes"], e["supersedeDenied"], e["turn"], legacy}
}
