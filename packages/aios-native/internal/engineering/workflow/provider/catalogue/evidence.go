package catalogue

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
)

var identifier = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

func readJSON(filename string) p.Value {
	raw, err := os.ReadFile(filename)
	if err != nil {
		return p.Null()
	}
	value, err := p.Parse(raw)
	if err != nil {
		return p.Null()
	}
	return value
}

func same(value p.Value, client, agent, session string) bool {
	return value.Kind == p.ObjectKind && p.S(value.Get("clientId")) == client &&
		p.S(value.Get("agentId")) == agent && p.S(value.Get("sessionId")) == session
}

func valid(smoke, provenance, metrics p.Value, id string) bool {
	client, session := p.S(smoke.Get("clientId")), p.S(smoke.Get("sessionId"))
	execution, counts := smoke.Get("execution"), smoke.Get("metrics")
	if !identifier.MatchString(client) || !identifier.MatchString(session) ||
		smoke.Get("schemaVersion").Kind != p.NumberKind || smoke.Get("schemaVersion").Num != 2 ||
		p.S(smoke.Get("kind")) != "aios.agent-live-smoke.v2" || p.S(smoke.Get("status")) != "pass" ||
		!same(smoke, client, id, session) || !same(execution, client, id, session) ||
		p.S(execution.Get("runner")) != "aios.harness.one-shot.v1" ||
		!identifier.MatchString(p.S(execution.Get("receiptId"))) ||
		execution.Get("exitCode").Kind != p.NumberKind || execution.Get("exitCode").Num != 0 {
		return false
	}
	for _, key := range []string{"stdoutSha256", "stderrSha256"} {
		if !digest.MatchString(p.S(execution.Get(key))) {
			return false
		}
	}
	invocation := execution.Get("invocation")
	if invocation.Get("command").Kind != p.StringKind || invocation.Get("command").Text == "" ||
		invocation.Get("cwd").Kind != p.StringKind || invocation.Get("cwd").Text == "" ||
		!digest.MatchString(p.S(invocation.Get("argsSha256"))) {
		return false
	}
	if execution.Get("observedAt").Kind != p.StringKind {
		return false
	}
	if _, ok := dates.Parse(execution.Get("observedAt").Text); !ok {
		return false
	}
	if p.S(counts.Get("sessionId")) != session ||
		!identifier.MatchString(p.S(counts.Get("preSendRefId"))) ||
		!identifier.MatchString(p.S(counts.Get("postReceiveRefId"))) {
		return false
	}
	if provenance.Get("schemaVersion").Kind != p.NumberKind || provenance.Get("schemaVersion").Num != 2 ||
		p.S(provenance.Get("kind")) != "aios.live-execution-provenance.v2" ||
		p.S(provenance.Get("status")) != "verified" || !same(provenance, client, id, session) ||
		p.S(provenance.Get("receiptId")) != p.S(execution.Get("receiptId")) {
		return false
	}
	for _, entry := range []struct{ kind, ref string }{{"pre_send", "preSendRefId"}, {"post_receive", "postReceiveRefId"}} {
		found := false
		for _, row := range p.List(metrics) {
			if row.Kind == p.ObjectKind && p.S(row.Get("session_id")) == session &&
				p.S(row.Get("client_id")) == client && p.S(row.Get("agent_id")) == id &&
				p.S(row.Get("event_kind")) == entry.kind && p.S(row.Get("ref_id")) == p.S(counts.Get(entry.ref)) &&
				!(row.Get("uncontrolled").Kind == p.BoolKind && row.Get("uncontrolled").Bool) &&
				!(row.Get("policy_violation").Kind == p.BoolKind && row.Get("policy_violation").Bool) &&
				p.Or(row.Get("saved_bytes"), 0).Number() > 0 && p.Or(row.Get("refs_count"), 0).Number() > 0 {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

type metricsFile struct {
	path     string
	modified int64
	records  p.Value
}

func metricFiles(root string) []metricsFile {
	entries, _ := os.ReadDir(filepath.Join(root, ".aios", "interception", "metrics"))
	out := []metricsFile{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		filename := filepath.Join(root, ".aios", "interception", "metrics", entry.Name())
		raw, err := os.ReadFile(filename)
		if err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		records := p.Arr()
		for _, line := range strings.Split(string(raw), "\n") {
			value, err := p.Parse([]byte(strings.TrimSpace(line)))
			if err == nil {
				records.Items = append(records.Items, value)
			}
		}
		out = append(out, metricsFile{filename, info.ModTime().UnixNano(), records})
	}
	sort.SliceStable(out, func(i, k int) bool { return out[i].modified > out[k].modified })
	return out
}

func verification(root, evidenceRoot, id string, metrics []metricsFile) p.Value {
	refs := p.Obj()
	smokePath := filepath.Join(evidenceRoot, ".aios", "agents", "smoke", id+".json")
	provenancePath := filepath.Join(evidenceRoot, ".aios", "agents", "provenance", id+".json")
	smoke, provenance := readJSON(smokePath), readJSON(provenancePath)
	for _, file := range metrics {
		if valid(smoke, provenance, file.records, id) {
			for _, entry := range []struct{ kind, path string }{{"smoke", smokePath}, {"provenance", provenancePath}, {"metrics", file.path}} {
				relative, err := filepath.Rel(root, entry.path)
				if err != nil && filepath.IsAbs(entry.path) {
					// Match Node path.relative when Windows volumes differ.
					relative = filepath.Clean(entry.path)
				}
				refs.Set(entry.kind, p.Str(relative))
			}
			break
		}
	}
	missing := p.Arr()
	for _, kind := range []string{"smoke", "metrics", "provenance"} {
		if !refs.Get(kind).Truthy() {
			missing.Items = append(missing.Items, p.Str(kind))
		}
	}
	status := "blocked"
	if len(missing.Items) == 0 {
		status = "verified"
	}
	return p.Object("status", status, "required", p.From([]string{"smoke", "metrics", "provenance"}), "refs", refs, "missing", missing)
}

func family(role string) string {
	switch {
	case p.Includes("planner|architect", role):
		return "core-planning"
	case role == "tdd-guide":
		return "implementation-discipline"
	case role == "implementer":
		return "implementation"
	case p.Includes("reviewer|code-reviewer", role):
		return "review"
	case role == "security-reviewer":
		return "security"
	case role == "build-error-resolver":
		return "failure-resolution"
	case role == "refactor-cleaner":
		return "maintenance"
	case role == "doc-updater":
		return "documentation"
	case role == "e2e-runner":
		return "verification"
	case p.Includes("evidence-auditor|client-surface-reviewer|install-governance-reviewer|interception-reviewer", role):
		return "governance"
	case role == "typescript-reviewer":
		return "language-review"
	case role == "react-reviewer":
		return "framework-review"
	default:
		return "specialized"
	}
}

func Build(root, evidenceRoot string) (p.Value, error) {
	cards, manifest, err := Load(root)
	if err != nil {
		return p.Value{}, err
	}
	if evidenceRoot == "" {
		evidenceRoot = root
	}
	metrics := metricFiles(evidenceRoot)
	agents, roleMap, lifecycles, families, blockedIDs := p.Arr(), p.Obj(), p.Obj(), p.Obj(), p.Arr()
	for _, id := range cards.Keys() {
		card := cards.Get(id)
		role := p.S(card.Get("role"))
		v := verification(root, evidenceRoot, id, metrics)
		lifecycle := "candidate"
		if p.S(v.Get("status")) == "verified" || p.Includes("rex-planner|rex-implementer|rex-reviewer|rex-security-reviewer|rex-smoke-runner|rex-token-steward", id) {
			lifecycle = "projected"
		}
		blockers := p.Arr()
		if lifecycle == "candidate" {
			blockers.Items = append(blockers.Items, p.Str("missing smoke evidence; agent is available as an ECC-inspired candidate but is not workflow-enabled for live orchestration"))
		}
		if p.S(v.Get("status")) != "verified" {
			names := []string{}
			for _, x := range v.Get("missing").Items {
				names = append(names, p.S(x)+" evidence")
			}
			blockers.Items = append(blockers.Items, p.Str("missing promotion evidence: "+strings.Join(names, ", ")))
		}
		group := family(role)
		enabled := lifecycle != "candidate" && p.S(v.Get("status")) == "verified" && len(blockers.Items) == 0
		if !enabled {
			blockedIDs.Items = append(blockedIDs.Items, p.Str(id))
		}
		lifecycles.Set(lifecycle, p.Num(lifecycles.Get(lifecycle).Num+1))
		families.Set(group, p.Num(families.Get(group).Num+1))
		roleMap.Set(role, p.Str(id))
		agents.Items = append(agents.Items, p.Object("agentId", id, "role", role, "roleFamily", group,
			"name", card.Get("name"), "description", card.Get("description"), "tools", card.Get("tools"),
			"model", card.Get("model"), "clientTargets", manifest.Get("generatedTargets"), "lifecycleState", lifecycle,
			"workflowEnabled", enabled, "sourceProvenance", p.Object("canonicalSource", "agent-sources/roles/"+id+".md",
				"eccInspired", true, "borrowedPattern", "default-agent-catalogue-and-command-workflow", "promotionStatus", lifecycle),
			"verification", v, "outputContract", card.Get("outputContract"), "handoffTarget", card.Get("handoffTarget"), "blockers", blockers))
	}
	return p.Object("schemaVersion", 1, "kind", "aios.agent-catalogue.v1", "generatedAt", p.Now(),
		"policy", "ecc-inspired-agents-require-smoke-before-live-workflow", "summary", p.Object("totalAgents", len(agents.Items),
			"byLifecycle", lifecycles, "byFamily", families), "strict", p.Object("blocked", len(blockedIDs.Items) > 0,
			"blockedAgentIds", blockedIDs, "rule", "candidate agents cannot participate in live orchestration until smoke evidence is recorded"),
		"roleMap", roleMap, "agents", agents), nil
}
