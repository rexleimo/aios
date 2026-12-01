package catalogue

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var gateDefinitions = []struct{ id, producer, pattern, validator string }{
	{"ecc-borrowing-manifest-present", "rex-client-surface-reviewer", "docs/reports/competitor-watchlist.json and ECC uplift plan refs", "borrowedPattern and AIOS-native replacement are both recorded"},
	{"projection-state-verified", "rex-install-governance-reviewer", ".aios/agents/provenance/*.json", "client projection hash/provenance exists for promoted surfaces"},
	{"mcp-inventory-clean", "rex-client-surface-reviewer", "mcp migration or doctor report", "no stale RTK/Caveman/legacy MCP aliases in active config"},
	{"interception-metrics-present", "rex-interception-reviewer", ".aios/interception/metrics/*.jsonl", "pre_send and post_receive metric events exist for managed runs"},
	{"evidence-manifest-present", "rex-evidence-auditor", ".aios/evidence/**/manifest.json", "manifest contains command, artifact, and metric refs"},
}
var extraGateDefinitions = []struct{ id, producer, pattern, validator string }{
	{"tests-pass", "quality-gate-runner", ".aios/context-db/**/events.jsonl or quality-gate-*.json", "verification.quality-gate result=passed"},
	{"security-review-pass", "rex-security-reviewer", "structured security-reviewer handoff JSON", "status=pass with zero high/critical findings"},
	{"failing-test-observed", "rex-tdd-guide", "test red-phase output ref", "test failed for expected missing behavior before implementation"},
	{"review-pass", "rex-code-reviewer", "structured code-reviewer handoff JSON", "status=pass or accepted-risk with explicit owner"},
	{"root-cause-recorded", "rex-build-error-resolver", "debug/root-cause handoff JSON", "rootCause field is populated before fixes"},
}

func passing(value j.Value) bool {
	return p.Includes("pass|passed|verified", strings.ToLower(text16.TrimSpace(p.S(value))))
}
func entries(value j.Value) bool { return value.Kind == j.Array && len(value.Items) > 0 }
func validateGate(gate string, value j.Value) (string, string) {
	if value.Kind != j.Object && value.Kind != j.Array {
		return "blocked", "missing gate evidence JSON"
	}
	if value.Get("gate").Truthy() && p.S(value.Get("gate")) != gate {
		return "blocked", "gate evidence must match gate id"
	}
	if !passing(j.First(value.Get("status"), value.Get("result"))) {
		return "blocked", "gate evidence status must pass"
	}
	switch gate {
	case "security-review-pass":
		high, critical := value.Get("findings").Get("high"), value.Get("findings").Get("critical")
		if high.Nullish() {
			high = p.Default(value.Get("highFindings"), 0)
		}
		if critical.Nullish() {
			critical = p.Default(value.Get("criticalFindings"), 0)
		}
		if high.JSNumber() > 0 || critical.JSNumber() > 0 {
			return "blocked", "security review has high or critical findings"
		}
	case "ecc-borrowing-manifest-present":
		if !value.Get("borrowedPattern").Truthy() || !value.Get("aiosNativeReplacement").Truthy() {
			return "blocked", "borrowedPattern and aiosNativeReplacement are required"
		}
	case "projection-state-verified":
		if !value.Get("projectionHashes").Truthy() || len(value.Get("projectionHashes").Keys()) == 0 || !entries(value.Get("provenanceRefs")) {
			return "blocked", "projection hashes and provenance refs are required"
		}
	case "mcp-inventory-clean":
		if value.Get("forbiddenAliasesPresent").Kind == j.Boolean && value.Get("forbiddenAliasesPresent").Bool || value.Get("staleAliases").Kind != j.Array || len(value.Get("staleAliases").Items) > 0 {
			return "blocked", "mcp inventory must explicitly report no stale RTK/Caveman aliases"
		}
	case "interception-metrics-present":
		pre, post := false, false
		for _, event := range p.List(value.Get("metricEvents")) {
			pre = pre || p.S(event) == "pre_send"
			post = post || p.S(event) == "post_receive"
		}
		saved := value.Get("savedBytes")
		if saved.Nullish() {
			saved = value.Get("saved_bytes")
		}
		if !pre || !post || saved.JSNumber() <= 0 {
			return "blocked", "interception metrics require pre_send, post_receive, and saved bytes"
		}
	}
	return "verified", ""
}
func manifestEvidence(root, evidenceRoot string) (j.Value, error) {
	var found string
	var walk func(string) error
	walk = func(directory string) error {
		entries, err := os.ReadDir(directory)
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			target := filepath.Join(directory, entry.Name())
			if entry.IsDir() {
				if err = walk(target); err != nil {
					return err
				}
			} else if entry.Type().IsRegular() && entry.Name() == "manifest.json" && found == "" {
				payload := readJSON(target)
				if !payload.Nullish() && passing(j.First(payload.Get("status"), payload.Get("result"))) && entriesValue(payload) {
					found = target
				}
			}
		}
		return nil
	}
	if err := walk(filepath.Join(evidenceRoot, ".aios", "evidence")); err != nil {
		return j.Value{}, err
	}
	if found != "" {
		relative, _ := filepath.Rel(root, found)
		return p.Object("status", "verified", "refs", []string{relative}), nil
	}
	return p.Object("status", "blocked", "refs", j.Arr(), "missing", "verified evidence manifest with command, artifact, and metric refs"), nil
}
func entriesValue(payload j.Value) bool {
	return entries(j.First(payload.Get("commandRefs"), payload.Get("commands"))) && entries(j.First(payload.Get("artifactRefs"), payload.Get("artifacts"))) && entries(j.First(payload.Get("metricRefs"), payload.Get("metrics")))
}
func qualityGates(root, evidenceRoot string) (j.Value, error) {
	ids := j.Arr()
	for _, definition := range gateDefinitions {
		ids.Items = append(ids.Items, j.Str(definition.id))
	}
	return QualityGates(root, evidenceRoot, ids)
}
func QualityDefinitions() j.Value {
	out := j.Obj()
	for _, definition := range append(append([]struct{ id, producer, pattern, validator string }{}, gateDefinitions...), extraGateDefinitions...) {
		out.Set(definition.id, p.Object("producer", definition.producer, "artifactRefPattern", definition.pattern, "validator", definition.validator))
	}
	return out
}
func QualityGates(root, evidenceRoot string, ids j.Value) (j.Value, error) {
	out := j.Arr()
	definitions := QualityDefinitions()
	for _, id := range p.List(ids) {
		definition := definitions.Get(p.S(id))
		if definition.Kind == j.Undefined {
			definition = p.Object("producer", "merge-gate", "artifactRefPattern", ".aios/evidence/**/manifest.json", "validator", "manual evidence review required")
		}
		gate := p.Object("gate", id)
		for _, key := range definition.Keys() {
			gate.Set(key, definition.Get(key))
		}
		if p.S(id) == "evidence-manifest-present" {
			value, err := manifestEvidence(root, evidenceRoot)
			if err != nil {
				return j.Value{}, err
			}
			for _, key := range value.Keys() {
				gate.Set(key, value.Get(key))
			}
		} else {
			file := filepath.Join(evidenceRoot, ".aios", "evidence", "quality-gates", p.S(id)+".json")
			status, missing := validateGate(p.S(id), readJSON(file))
			refs := j.Arr()
			if status == "verified" {
				relative, _ := filepath.Rel(root, file)
				refs.Items = append(refs.Items, j.Str(relative))
			}
			gate.Set("status", j.Str(status))
			gate.Set("refs", refs)
			gate.Set("missing", j.Str(missing))
		}
		out.Items = append(out.Items, gate)
	}
	return out, nil
}
func EvidenceProjection(operation string, input j.Value, root, evidenceRoot string) (j.Value, error) {
	switch operation {
	case "definitions":
		return QualityDefinitions(), nil
	case "read":
		return readJSON(p.S(input)), nil
	case "passing":
		return j.Bool(passing(input)), nil
	case "entries":
		return j.Bool(entries(input)), nil
	case "refs":
		return j.Bool(entriesValue(input)), nil
	case "validate":
		status, missing := validateGate(p.S(input.Get("gate")), input.Get("payload"))
		return p.Object("status", status, "missing", missing), nil
	case "manifest":
		return manifestEvidence(root, evidenceRoot)
	case "one":
		values, err := QualityGates(root, evidenceRoot, j.Arr(input.Get("gate")))
		if err != nil {
			return j.Value{}, err
		}
		return values.Items[0], nil
	case "many":
		return QualityGates(root, evidenceRoot, input.Get("qualityGates"))
	}
	return j.Value{}, fmt.Errorf("unknown quality evidence projection: %s", operation)
}
