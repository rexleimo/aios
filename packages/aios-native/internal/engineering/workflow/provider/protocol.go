// Package provider validates the host-owned Skill and Agent output protocols.
package provider

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

const Prefix = "AIOS_REX_EVIDENCE="

var placeholder = regexp.MustCompile(`(?i)artifact-or-command-ref|placeholder|真实存在|todo|tbd`)
var refPattern = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:.+`)

func closed(value j.Value, fields string, label string) error {
	if value.Kind != j.Object {
		return TypeError("%s must be an object", label)
	}
	for _, key := range value.Keys() {
		if !p.Includes(fields, key) {
			return fmt.Errorf("%s has unknown field: %s", label, key)
		}
	}
	return nil
}
func Evidence(raw j.Value) (j.Value, error) {
	if raw.Kind != j.Array || len(raw.Items) == 0 {
		return raw, TypeError("rex evidence envelope requires a non-empty evidence array")
	}
	if len(raw.Items) > 64 {
		return raw, TypeError("rex evidence envelope exceeds 64 evidence items")
	}
	out := j.Arr()
	for i, item := range raw.Items {
		if item.Kind != j.Object && item.Kind != j.Array {
			return out, TypeError("evidence %d must be an object", i)
		}
		for _, key := range item.Keys() {
			if !p.Includes("kind|refs", key) {
				return out, TypeError("evidence %d contains an unknown field", i)
			}
		}
		kind := p.Trim(item.Get("kind"))
		if kind == "" {
			return out, TypeError("evidence %d requires kind", i)
		}
		refs := j.Arr()
		for _, r := range p.List(item.Get("refs")) {
			s := text16.TrimSpace(r.JSString())
			if s != "" {
				refs.Items = append(refs.Items, j.Str(s))
			}
		}
		if len(refs.Items) == 0 {
			return out, TypeError("evidence %s requires refs", kind)
		}
		if len(refs.Items) > 32 {
			return out, TypeError("evidence %s exceeds 32 refs", kind)
		}
		for _, r := range refs.Items {
			if placeholder.MatchString(r.Text) || !refPattern.MatchString(r.Text) {
				return out, fmt.Errorf("evidence %s contains an invalid or placeholder ref: %s", kind, r.Text)
			}
		}
		out.Items = append(out.Items, p.Object("kind", kind, "refs", refs))
	}
	return out, nil
}
func SkillEnvelope(output, activationID, capabilityID string) (j.Value, error) {
	matches := []string{}
	for _, line := range strings.Split(output, "\n") {
		line = text16.TrimSpace(line)
		if strings.HasPrefix(line, Prefix) {
			matches = append(matches, strings.TrimPrefix(line, Prefix))
		}
	}
	if len(matches) == 0 {
		return p.Of(nil), nil
	}
	if len(matches) > 1 {
		return j.Value{}, fmt.Errorf("provider output contains multiple rex evidence envelopes")
	}
	payload := text16.TrimSpace(matches[0])
	if payload == "" {
		return j.Value{}, fmt.Errorf("rex evidence envelope payload is empty")
	}
	if len(text16.Units(payload)) > 65536 {
		return j.Value{}, fmt.Errorf("rex evidence envelope payload is too large")
	}
	value, err := j.Parse([]byte(payload))
	if err != nil {
		return value, fmt.Errorf("invalid rex evidence envelope JSON: %w", err)
	}
	if err = closed(value, "schemaVersion|activationId|evidence|testabilityDecision|requirementsDecision|wayfinderArtifact|planningArtifact", "rex evidence envelope"); err != nil {
		return value, err
	}
	if value.Get("schemaVersion").Kind != j.Number || value.Get("schemaVersion").Num != 1 {
		return value, fmt.Errorf("unsupported rex evidence schemaVersion: %s", value.Get("schemaVersion").JSString())
	}
	id := p.Trim(value.Get("activationId"))
	if id == "" {
		return value, TypeError("rex evidence envelope requires activationId")
	}
	if activationID != "" && id != activationID {
		return value, fmt.Errorf("rex evidence activationId mismatch: expected %s, received %s", activationID, id)
	}
	if capabilityID != "software.navigation.wayfind" && capabilityID != "software.planning.sequence" && (p.Has(value, "wayfinderArtifact") || p.Has(value, "planningArtifact")) {
		return value, fmt.Errorf("capability artifact does not match the current capability")
	}
	value.Set("activationId", j.Str(id))
	return value, nil
}
func Skill(output, activationID, capabilityID string) (j.Value, error) {
	value, err := SkillEnvelope(output, activationID, capabilityID)
	if err != nil || value.Nullish() {
		return value, err
	}
	evidence, err := Evidence(value.Get("evidence"))
	if err != nil {
		return value, err
	}
	value.Set("evidence", evidence)
	return value, nil
}
func Agent(output string, command j.Value) (j.Value, error) {
	provider := command.Get("provider")
	if p.S(provider.Get("kind")) != "agent" {
		return j.Value{}, TypeError("Agent handoff requires an Agent Provider Command")
	}
	value, err := j.Parse([]byte(text16.TrimSpace(output)))
	if err != nil {
		return value, fmt.Errorf("Agent Provider output must be a single JSON object")
	}
	if value.Kind != j.Object {
		return value, TypeError("Agent Provider output must be a single JSON object")
	}
	fields := "schemaVersion|agentId|role|status|findings|blockers|evidenceRefs|filesReviewed|recommendedNextSteps"
	if err = closed(value, fields, "Agent handoff"); err != nil {
		return value, err
	}
	for _, key := range strings.Split(fields, "|") {
		if !p.Has(value, key) {
			return value, fmt.Errorf("Agent handoff requires %s", key)
		}
	}
	if value.Get("schemaVersion").Kind != j.Number || value.Get("schemaVersion").Num != 1 {
		return value, fmt.Errorf("unsupported Agent handoff schemaVersion: %s", value.Get("schemaVersion").JSString())
	}
	for _, key := range []string{"agentId", "role"} {
		expected := p.S(provider.Get("id"))
		if key == "role" {
			expected = p.S(provider.Get("role"))
		}
		actual := p.Trim(value.Get(key))
		if actual != expected {
			return value, fmt.Errorf("Agent handoff %s mismatch: expected %s, received %s", key, expected, p.S(p.Or(j.Str(actual), "(empty)")))
		}
		value.Set(key, j.Str(actual))
	}
	status := p.Trim(value.Get("status"))
	if !p.Includes("pass|blocked|needs-input|fail", status) {
		return value, fmt.Errorf("unsupported Agent handoff status: %s", p.S(p.Or(j.Str(status), "(empty)")))
	}
	value.Set("status", j.Str(status))
	for _, key := range []string{"findings", "blockers", "evidenceRefs", "filesReviewed", "recommendedNextSteps"} {
		raw := value.Get(key)
		if raw.Kind != j.Array {
			return value, TypeError("Agent handoff %s must be an array", key)
		}
		out := j.Arr()
		for i, x := range raw.Items {
			if x.Kind != j.String || text16.TrimSpace(x.Text) == "" {
				return value, TypeError("Agent handoff %s[%d] must be a non-empty string", key, i)
			}
			out.Items = append(out.Items, j.Str(text16.TrimSpace(x.Text)))
		}
		if len(out.Items) == 0 && (key == "evidenceRefs" || status == "pass" && (key == "findings" || key == "filesReviewed")) {
			return value, TypeError("Agent handoff %s must not be empty", key)
		}
		value.Set(key, out)
	}
	if status == "pass" && len(value.Get("blockers").Items) > 0 {
		return value, fmt.Errorf("Agent pass handoff cannot contain blockers")
	}
	if status != "pass" && len(value.Get("blockers").Items) == 0 {
		return value, fmt.Errorf("Agent %s handoff requires at least one blocker", status)
	}
	for _, r := range value.Get("evidenceRefs").Items {
		if placeholder.MatchString(r.Text) {
			return value, fmt.Errorf("Agent handoff contains a placeholder evidence ref")
		}
	}
	return value, nil
}
