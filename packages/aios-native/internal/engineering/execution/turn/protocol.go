package turn

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Command struct {
	ActivationID     string                          `json:"activationId"`
	CapabilityID     string                          `json:"capabilityId"`
	ExecutionToken   string                          `json:"executionToken"`
	Provider         struct{ Kind, ID, Role string } `json:"provider"`
	ExpectedEvidence []json.RawMessage               `json:"expectedEvidence"`
}

var placeholder = regexp.MustCompile(`(?i)artifact-or-command-ref|placeholder|真实存在|todo|tbd`)
var protocolRef = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:.+`)

func ParseSkill(output string, command Command) (map[string]json.RawMessage, error) {
	lines := []string{}
	for _, line := range strings.Split(output, "\n") {
		line = text16.TrimSpace(strings.TrimSuffix(line, "\r"))
		if strings.HasPrefix(line, "AIOS_REX_EVIDENCE=") {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil, nil
	}
	if len(lines) > 1 {
		return nil, errors.New("provider output contains multiple rex evidence envelopes")
	}
	payload := text16.TrimSpace(strings.TrimPrefix(lines[0], "AIOS_REX_EVIDENCE="))
	if payload == "" {
		return nil, errors.New("rex evidence envelope payload is empty")
	}
	if len(text16.Units(payload)) > 65536 {
		return nil, errors.New("rex evidence envelope payload is too large")
	}
	var row map[string]json.RawMessage
	if err := text16.Unmarshal([]byte(payload), &row); err != nil {
		return nil, fmt.Errorf("invalid rex evidence envelope JSON: %w", err)
	}
	if row == nil {
		return nil, errors.New("rex evidence envelope must be an object")
	}
	for key := range row {
		if !Member(key, []string{"schemaVersion", "activationId", "evidence", "testabilityDecision", "requirementsDecision", "wayfinderArtifact", "planningArtifact"}) {
			return nil, fmt.Errorf("rex evidence envelope has unknown field: %s", key)
		}
	}
	if string(row["schemaVersion"]) != "1" {
		return nil, errors.New("unsupported rex evidence schemaVersion")
	}
	var activation string
	_ = text16.Unmarshal(row["activationId"], &activation)
	activation = text16.TrimSpace(activation)
	if activation == "" {
		return nil, errors.New("rex evidence envelope requires activationId")
	}
	if command.ActivationID != "" && activation != command.ActivationID {
		return nil, errors.New("rex evidence activationId mismatch")
	}
	var evidence []map[string]json.RawMessage
	if err := text16.Unmarshal(row["evidence"], &evidence); err != nil || len(evidence) == 0 {
		return nil, errors.New("rex evidence envelope requires a non-empty evidence array")
	}
	if len(evidence) > 64 {
		return nil, errors.New("rex evidence envelope exceeds 64 evidence items")
	}
	for index, item := range evidence {
		for key := range item {
			if key != "kind" && key != "refs" {
				return nil, fmt.Errorf("evidence %d contains an unknown field", index)
			}
		}
		kindValue, _ := j.Parse(item["kind"])
		if err := kindValue.CheckCoercion(); err != nil {
			return nil, err
		}
		kind := text16.TrimSpace(j.First(kindValue, j.Str("")).JSString())
		if kind == "" {
			return nil, fmt.Errorf("evidence %d requires kind", index)
		}
		refs, parseErr := j.Parse(item["refs"])
		if parseErr != nil || refs.Kind != j.Array {
			return nil, fmt.Errorf("evidence %s requires refs", kind)
		}
		selected := []string{}
		for _, ref := range refs.Items {
			if err := ref.CheckCoercion(); err != nil {
				return nil, err
			}
			text := text16.TrimSpace(ref.JSString())
			if text != "" {
				selected = append(selected, text)
			}
		}
		if len(selected) == 0 {
			return nil, fmt.Errorf("evidence %s requires refs", kind)
		}
		if len(selected) > 32 {
			return nil, fmt.Errorf("evidence %s exceeds 32 refs", kind)
		}
		for _, ref := range selected {
			if placeholder.MatchString(ref) || !protocolRef.MatchString(ref) {
				return nil, fmt.Errorf("evidence %s contains an invalid or placeholder ref: %s", kind, ref)
			}
		}
		item["kind"], _ = text16.Marshal(kind)
		item["refs"], _ = text16.Marshal(selected)
	}
	row["evidence"], _ = text16.Marshal(evidence)
	if command.CapabilityID == "navigation.wayfind" {
		if row["wayfinderArtifact"] == nil || row["planningArtifact"] != nil {
			return nil, errors.New("Wayfinder capability requires matching artifact")
		}
	} else if command.CapabilityID == "planning.sequence" {
		if row["planningArtifact"] == nil || row["wayfinderArtifact"] != nil {
			return nil, errors.New("Planning capability requires matching artifact")
		}
	} else if row["wayfinderArtifact"] != nil || row["planningArtifact"] != nil {
		return nil, errors.New("capability artifact does not match the current capability")
	}
	return row, nil
}
func ParseAgent(output string, command Command) (map[string]json.RawMessage, error) {
	if command.Provider.Kind != "agent" {
		return nil, errors.New("Agent handoff requires an Agent Provider Command")
	}
	var row map[string]json.RawMessage
	if text16.Unmarshal([]byte(text16.TrimSpace(output)), &row) != nil || row == nil {
		return nil, errors.New("Agent Provider output must be a single JSON object")
	}
	fields := []string{"schemaVersion", "agentId", "role", "status", "findings", "blockers", "evidenceRefs", "filesReviewed", "recommendedNextSteps"}
	for key := range row {
		if !Member(key, fields) {
			return nil, fmt.Errorf("Agent handoff has unknown field: %s", key)
		}
	}
	for _, key := range fields {
		if row[key] == nil {
			return nil, fmt.Errorf("Agent handoff requires %s", key)
		}
	}
	if string(row["schemaVersion"]) != "1" {
		return nil, errors.New("unsupported Agent handoff schemaVersion")
	}
	stringsAt := map[string]string{}
	for _, key := range []string{"agentId", "role", "status"} {
		var value string
		_ = text16.Unmarshal(row[key], &value)
		stringsAt[key] = text16.TrimSpace(value)
	}
	if stringsAt["agentId"] != command.Provider.ID {
		return nil, errors.New("Agent handoff agentId mismatch")
	}
	if stringsAt["role"] != command.Provider.Role {
		return nil, errors.New("Agent handoff role mismatch")
	}
	status := stringsAt["status"]
	if !Member(status, []string{"pass", "blocked", "needs-input", "fail"}) {
		return nil, errors.New("unsupported Agent handoff status")
	}
	lists := map[string][]string{}
	for _, key := range []string{"findings", "blockers", "evidenceRefs", "filesReviewed", "recommendedNextSteps"} {
		var list []string
		if text16.Unmarshal(row[key], &list) != nil || list == nil {
			return nil, fmt.Errorf("Agent handoff %s must be an array", key)
		}
		for i, value := range list {
			list[i] = text16.TrimSpace(value)
			if list[i] == "" {
				return nil, fmt.Errorf("Agent handoff %s[%d] must be a non-empty string", key, i)
			}
		}
		lists[key] = list
		row[key], _ = text16.Marshal(list)
	}
	if len(lists["evidenceRefs"]) == 0 || status == "pass" && (len(lists["findings"]) == 0 || len(lists["filesReviewed"]) == 0) {
		return nil, errors.New("Agent pass handoff requires findings, evidenceRefs and filesReviewed")
	}
	if status == "pass" && len(lists["blockers"]) > 0 {
		return nil, errors.New("Agent pass handoff cannot contain blockers")
	}
	if status != "pass" && len(lists["blockers"]) == 0 {
		return nil, fmt.Errorf("Agent %s handoff requires at least one blocker", status)
	}
	for _, ref := range lists["evidenceRefs"] {
		if placeholder.MatchString(ref) {
			return nil, errors.New("Agent handoff contains a placeholder evidence ref")
		}
	}
	return row, nil
}
