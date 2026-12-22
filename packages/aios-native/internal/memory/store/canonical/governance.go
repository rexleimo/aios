package canonical

import (
	"fmt"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/extraction"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/trust"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
)

var producers = []string{"agent", "human", "runtime", "tool", "manual"}

func sourceHash(v any) string {
	vstr := strings.TrimPrefix(strings.ToLower(text(firstTruthy(v, ""))), "sha256:")
	if len(vstr) != 64 {
		return ""
	}
	for _, r := range vstr {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return ""
		}
	}
	return vstr
}

func storedProvenance(raw any) Event {
	r := object(raw)
	trust := text(r["trust"])
	if !contains([]string{"runtime_attested", "local_manual", "legacy_unknown"}, trust) {
		trust = "legacy_unknown"
	}
	producer := strings.ToLower(text(r["producerType"]))
	if !contains(producers, producer) {
		producer = "manual"
	}
	out := Event{"schemaVersion": 1, "trust": trust, "producerType": producer, "agentId": NormalizeAgent(str(firstTruthy(r["agentId"], ""))), "sourceHash": sourceHash(r["sourceHash"]), "capabilities": uniqueStrings(r["capabilities"], false)}
	for _, key := range []string{"principalId", "sessionId", "runId", "activationId", "policyRevision", "sourceRef"} {
		out[key] = text(firstTruthy(r[key], ""))
	}
	return out
}

func claimStatus(value any, p Event) string {
	status := strings.ToLower(text(firstTruthy(value, "")))
	if contains([]string{"candidate", "verified", "observed", "legacy_unknown"}, status) {
		return status
	}
	if p["trust"] == "legacy_unknown" {
		return "legacy_unknown"
	}
	if p["trust"] == "runtime_attested" && p["producerType"] == "agent" {
		return "candidate"
	}
	return "verified"
}

func authority(raw any, scope, agent string) (role, owner, status string, p Event) {
	r := NormalizeRuntimeIdentity(raw)
	principal := text(firstTruthy(r["principalId"], ""))
	agent = NormalizeAgent(agent)
	if principal == "" {
		return "user", agent, "verified", Event{"schemaVersion": 1, "trust": "local_manual", "producerType": "manual", "principalId": "local-user", "agentId": agent, "sessionId": "", "runId": "", "activationId": "", "policyRevision": "memo-manual-v1", "sourceRef": "manual:memo-write", "sourceHash": "", "capabilities": []string{"memo:publish-shared"}}
	}
	producer := strings.ToLower(text(r["producerType"]))
	if !contains(producers, producer) {
		producer = "runtime"
	}
	role = strings.ToLower(text(r["role"]))
	if !contains([]string{"assistant", "user", "system", "tool"}, role) {
		role = "user"
		if producer == "agent" {
			role = "assistant"
		}
		if producer == "tool" {
			role = "tool"
		}
	}
	owner = NormalizeAgent(str(firstTruthy(r["agentId"], "")))
	if owner == "" {
		owner = agent
	}
	capabilities := uniqueStrings(r["capabilities"], false)
	status = "verified"
	if scope == "project_shared" && producer != "human" && !contains(capabilities, "memo:publish-shared") && !contains(capabilities, "memo:promote-shared") {
		status = "candidate"
	}
	p = Event{"schemaVersion": 1, "trust": "runtime_attested", "producerType": producer, "principalId": principal, "agentId": NormalizeAgent(str(firstTruthy(r["agentId"], ""))), "sourceHash": sourceHash(r["sourceHash"]), "capabilities": capabilities}
	for _, key := range []string{"sessionId", "runId", "activationId", "policyRevision", "sourceRef"} {
		p[key] = text(firstTruthy(r[key], ""))
	}
	return
}

func formatISO(t time.Time) string {
	t = t.UTC()
	// ECMAScript TimeClip rejects dates outside +/- 100 million days.
	if millis := t.UnixMilli(); millis < -8640000000000000 || millis > 8640000000000000 {
		return ""
	}
	year := fmt.Sprintf("%04d", t.Year())
	if t.Year() < 0 {
		year = fmt.Sprintf("-%06d", -t.Year())
	} else if t.Year() > 9999 {
		year = fmt.Sprintf("+%06d", t.Year())
	}
	return year + t.Format("-01-02T15:04:05.000Z")
}
func FormatISO(t time.Time) string { return formatISO(t) }

// NormalizeISO follows JavaScript's ISO and V8 legacy timestamp grammar.
func NormalizeISO(v any) string {
	raw := text(firstTruthy(v, ""))
	if raw == "" {
		return ""
	}
	if t, ok := dates.Parse(raw); ok {
		return formatISO(t)
	}
	return ""
}

func normalizeDenials(raw any) []Event {
	result := []Event{}
	seen := map[string]bool{}
	for _, item := range list(raw) {
		r := object(item)
		id := text(firstTruthy(r["eventId"], ""))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		reason := text(firstTruthy(r["reason"], "scope_or_principal_mismatch"))
		if reason == "" {
			reason = "scope_or_principal_mismatch"
		}
		result = append(result, Event{"eventId": id, "reason": reason})
	}
	return result
}
func eventSpace(e Event) string {
	return lower(text(firstTruthy(e["spaceKey"], e["space"], "default")))
}
func eventScope(e Event) string {
	scope := scopeSeparators.ReplaceAllString(lower(text(firstTruthy(e["scope"], "project_shared"))), "_")
	switch scope {
	case "shared", "project", "global":
		return "project_shared"
	case "private", "agent":
		return "agent_private"
	}
	return scope
}
func eventAgent(e Event) string {
	return NormalizeAgent(str(firstTruthy(e["agent"], e["agentNamespace"], "")))
}

func CanSupersedeEvent(source, target Event) bool {
	if eventSpace(source) != eventSpace(target) {
		return false
	}
	ss, ts := eventScope(source), eventScope(target)
	if ss == "project_shared" {
		if ts == "agent_private" {
			return text(source["promotionOf"]) != "" && claimStatus(source["claimStatus"], object(source["provenance"])) == "verified"
		}
		return true
	}
	return ss == ts && (ss == "agent_private" || ss == "agent_ephemeral") && eventAgent(source) != "" && eventAgent(source) == eventAgent(target)
}

func partitionSupersedes(source Event, events []Event) ([]string, []Event) {
	byID := map[string]Event{}
	for _, event := range events {
		byID[str(event["eventId"])] = event
	}
	allowed := []string{}
	denied := []Event{}
	for _, id := range uniqueStrings(source["supersedes"], false) {
		target, ok := byID[id]
		reason := ""
		if !ok {
			reason = "unknown_target"
		} else if !CanSupersedeEvent(source, target) {
			reason = "scope_or_principal_mismatch"
		}
		if reason == "" {
			allowed = append(allowed, id)
		} else {
			denied = append(denied, Event{"eventId": id, "reason": reason})
		}
	}
	return allowed, denied
}

// FilterTemporal folds authorized links on fresh rows and optionally retains
// invalidated facts. asOf is an absolute timestamp; empty means current time.
func FilterTemporal(events []Event, asOf string, includeInvalid bool) []Event {
	rows := make([]Event, len(events))
	byID := map[string]Event{}
	for i, event := range events {
		row := Event{}
		for k, v := range event {
			row[k] = v
		}
		rows[i] = row
		if truthy(row["eventId"]) {
			byID[str(row["eventId"])] = row
		}
	}
	for _, row := range rows {
		if row["claimStatus"] == "candidate" {
			continue
		}
		at := NormalizeISO(firstTruthy(row["validAt"], row["ts"]))
		if at == "" {
			continue
		}
		for _, id := range uniqueStrings(row["supersedes"], false) {
			target := byID[id]
			if target == nil || id == str(row["eventId"]) || !CanSupersedeEvent(row, target) {
				continue
			}
			if old := text(target["invalidAt"]); old != "" && old <= at {
				continue
			}
			target["invalidAt"] = at
			target["supersededBy"] = row["eventId"]
		}
	}
	if includeInvalid {
		return rows
	}
	at := NormalizeISO(asOf)
	if at == "" {
		at = nowISO()
	}
	out := []Event{}
	for _, row := range rows {
		valid := NormalizeISO(firstTruthy(row["validAt"], row["ts"]))
		invalid := NormalizeISO(row["invalidAt"])
		if valid != "" && valid > at || invalid != "" && invalid <= at {
			continue
		}
		out = append(out, row)
	}
	return out
}

type constructionMode uint8

const (
	authoredEvent constructionMode = iota
	storedEvent
	legacyEvent
)

// constructEvent is the only write constructor. Stored reconstruction retains
// governed authority; authored and legacy writes derive manual/runtime authority.
func constructEvent(storage string, options Event, mode constructionMode) (Event, error) {
	space := NormalizeSpace(str(firstTruthy(options["space"], "default")))
	safe := SanitizeSpace(space)
	scope, err := NormalizeScope(str(firstTruthy(options["scope"], "project_shared")))
	if err != nil {
		return nil, err
	}
	role, agent, status, provenance := authority(options["runtimeIdentity"], scope, str(firstTruthy(options["agent"], "")))
	if mode == storedEvent {
		role = str(firstTruthy(options["role"], "user"))
		agent = NormalizeAgent(str(firstTruthy(options["agent"], "")))
		provenance = storedProvenance(options["provenance"])
		status = claimStatus(options["claimStatus"], provenance)
	}
	ts := str(firstTruthy(options["ts"], nowISO()))
	id := options["eventId"]
	if mode == authoredEvent {
		ts, id = nowISO(), nil
	}
	if !truthy(id) {
		u, err := uuid()
		if err != nil {
			return nil, err
		}
		id = "memo:" + safe + ":" + timestampID.ReplaceAllString(ts, "") + "-" + u[:8]
	}
	valid := NormalizeISO(options["validAt"])
	if valid == "" {
		valid = NormalizeISO(ts)
	}
	trustClass := trust.Resolve(text(options["trustChannel"]), text(options["trustClass"]))
	if mode == storedEvent {
		trustClass = trust.Normalize(text(options["trustClass"]))
	}
	e := Event{"schemaVersion": 1, "eventId": id, "storage": storage, "space": space, "spaceKey": safe, "ts": ts, "role": role, "kind": "memo", "text": text(options["text"]), "refs": uniqueStrings(options["refs"], true), "scope": scope, "agent": agent, "claimStatus": status, "trustClass": string(trustClass), "provenance": provenance, "validAt": valid}
	if redactions := normalizeRedactions(options["redactions"]); len(redactions) > 0 {
		e["redactions"] = redactions
	}
	if patches := uniqueStrings(options["patchOf"], false); len(patches) > 0 {
		e["patchOf"] = patches
	}
	if seq, exists := options["seq"]; exists {
		e["seq"] = seq
	}
	entities, evidence, confidence := extractionEntities(options["entities"]), text(options["evidenceRef"]), text(options["confidence"])
	if len(entities) > 0 {
		e["entities"] = entities
	}
	if len(entities) > 0 || evidence != "" || confidence != "" {
		confidence, err = extraction.Confidence(options["confidence"], false)
		if err != nil {
			problem := err.(*extraction.Error)
			return nil, &Error{Code: problem.Code, Message: problem.Message}
		}
		e["confidence"] = confidence
	}
	evidence, err = extraction.EvidenceRef(options["evidenceRef"], false)
	if err != nil {
		problem := err.(*extraction.Error)
		return nil, &Error{Code: problem.Code, Message: problem.Message}
	}
	if evidence != "" {
		e["evidenceRef"] = evidence
	}
	if truthy(options["promotionOf"]) {
		e["promotionOf"] = text(options["promotionOf"])
	}
	if supersedes := uniqueStrings(options["supersedes"], false); len(supersedes) > 0 {
		e["supersedes"] = supersedes
	}
	if denials := normalizeDenials(options["supersedeDenied"]); len(denials) > 0 {
		e["supersedeDenied"] = denials
	}
	// Canonical reads and authored partitioning already produced these denials.
	if denials, ok := options["supersedeDenied"].([]Event); ok && len(denials) > 0 {
		e["supersedeDenied"] = denials
	}
	for _, key := range []string{"turn", "legacy"} {
		switch options[key].(type) {
		case map[string]any, Event, []any:
			e[key] = options[key]
		}
	}
	return e, nil
}

// ProvenanceDocument is the normalized source's fixed property-order port.
func ProvenanceDocument(raw any) any {
	p := object(raw)
	return struct {
		SchemaVersion  any `json:"schemaVersion"`
		Trust          any `json:"trust"`
		ProducerType   any `json:"producerType"`
		PrincipalID    any `json:"principalId"`
		AgentID        any `json:"agentId"`
		SessionID      any `json:"sessionId"`
		RunID          any `json:"runId"`
		ActivationID   any `json:"activationId"`
		PolicyRevision any `json:"policyRevision"`
		SourceRef      any `json:"sourceRef"`
		SourceHash     any `json:"sourceHash"`
		Capabilities   any `json:"capabilities"`
	}{p["schemaVersion"], p["trust"], p["producerType"], p["principalId"], p["agentId"], p["sessionId"], p["runId"], p["activationId"], p["policyRevision"], p["sourceRef"], p["sourceHash"], p["capabilities"]}
}

func NormalizeRuntimeIdentity(raw any) Event {
	r := object(raw)
	principal := text(firstTruthy(r["principalId"], ""))
	if principal == "" {
		return nil
	}
	producer := lower(text(r["producerType"]))
	if !contains(producers, producer) {
		producer = "runtime"
	}
	role := lower(text(r["role"]))
	if !contains([]string{"assistant", "user", "system", "tool"}, role) {
		role = "user"
		if producer == "agent" {
			role = "assistant"
		} else if producer == "tool" {
			role = "tool"
		}
	}
	out := Event{"producerType": producer, "principalId": principal, "agentId": NormalizeAgent(str(firstTruthy(r["agentId"], ""))), "role": role, "sourceHash": sourceHash(r["sourceHash"]), "capabilities": uniqueStrings(r["capabilities"], false)}
	for _, key := range []string{"sessionId", "runId", "activationId", "policyRevision", "sourceRef"} {
		out[key] = text(firstTruthy(r[key], ""))
	}
	return out
}
func StoredProvenance(raw any) Event               { return storedProvenance(raw) }
func ClaimStatus(raw any, provenance Event) string { return claimStatus(raw, provenance) }
func BuildAuthority(raw any, scope, agent string) Event {
	role, owner, status, p := authority(raw, scopeSeparators.ReplaceAllString(lower(text(scope)), "_"), agent)
	return Event{"role": role, "agent": owner, "claimStatus": status, "provenance": p}
}
func PartitionSupersedes(source Event, events []Event) ([]string, []Event) {
	return partitionSupersedes(source, events)
}
func SupersedeDenials(raw any) []Event { return normalizeDenials(raw) }
