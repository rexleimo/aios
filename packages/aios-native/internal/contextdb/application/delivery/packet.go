package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
)

type packetBase struct {
	packet, receipt                                map[string]any
	packetPath, receiptPath, packetRef, receiptRef string
	sources                                        []source
	task                                           map[string]any
}

var unsafeSegment = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func segment(v, fallback string) string {
	s := strings.Trim(unsafeSegment.ReplaceAllString(strings.TrimSpace(v), "-"), "-")
	if s == "" {
		return fallback
	}
	return s
}
func stringList(v any) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, item := range array(v) {
		text := trim(item)
		if text != "" && !seen[text] {
			seen[text] = true
			out = append(out, text)
		}
	}
	return out
}
func normalizeTask(v map[string]any, index int) map[string]any {
	id := trim(first(v["id"], "t"+strconv.Itoa(index+1)))
	out := obj("id", id, "title", trim(first(v["title"], id)), "contextRevision", trim(v["contextRevision"]))
	for _, key := range []string{"targets", "allowedWrites", "interfaces", "verification"} {
		out[key] = stringList(v[key])
	}
	requirements := []map[string]any{}
	for n, item := range array(v["contextRequirements"]) {
		switch req := item.(type) {
		case string:
			if ref := strings.TrimSpace(req); ref != "" {
				requirements = append(requirements, obj("ref", ref, "reason", "Declared required context", "required", true, "verification", []string{}))
			}
		case map[string]any:
			ref := trim(first(req["ref"], req["path"], ""))
			if ref == "" {
				continue
			}
			required := true
			if b, ok := req["required"].(bool); ok {
				required = b
			}
			next := obj("ref", ref, "reason", trim(first(req["reason"], fmt.Sprintf("Declared context requirement %d", n+1))), "required", required, "verification", stringList(req["verification"]))
			if value.Truth(req["expectedHash"]) {
				next["expectedHash"] = trim(req["expectedHash"])
			}
			requirements = append(requirements, next)
		}
	}
	out["contextRequirements"] = requirements
	return out
}
func (s Service) build(ctx context.Context, r ContextRequest) (packetBase, error) {
	base := packetBase{}
	if r.Root == "" {
		return base, fmt.Errorf("buildExecutionContextPacket requires rootDir")
	}
	var decoded any
	if err := json.Unmarshal(r.Plan, &decoded); err != nil {
		return base, err
	}
	var plan map[string]any
	switch p := decoded.(type) {
	case map[string]any:
		plan = p
	case []any:
		plan = map[string]any{}
	default:
		return base, fmt.Errorf("buildExecutionContextPacket requires plan")
	}
	mode := strings.ToLower(strings.TrimSpace(r.Mode))
	if mode == "" {
		mode = "observe"
	}
	if mode != "observe" && mode != "off" {
		return base, fmt.Errorf("execution context mode must be one of: off, observe")
	}
	if mode == "off" {
		return base, nil
	}
	found := false
	for index, taskItem := range array(plan["tasks"]) {
		if taskItem == nil {
			continue
		}
		taskMap, ok := taskItem.(map[string]any)
		if !ok {
			continue
		}
		if str(taskMap["id"]) == r.TaskID {
			base.task = normalizeTask(taskMap, index)
			found = true
			break
		}
	}
	if !found {
		return base, fmt.Errorf("execution context task not found: %s", r.TaskID)
	}
	items := []map[string]any{}
	manifest := []map[string]any{}
	requirements := []map[string]any{}
	decisions := []map[string]any{}
	summary := obj("required", 0, "read", 0, "unread", 0, "missing", 0)
	for _, reqItem := range array(base.task["contextRequirements"]) {
		req, _ := reqItem.(map[string]any)
		source, err := readSource(ctx, r.Root, str(req["ref"]), "", false)
		if err != nil {
			return base, err
		}
		base.sources = append(base.sources, source)
		item := obj("ref", source.ref, "reason", req["reason"], "required", req["required"], "verification", req["verification"], "exists", source.exists, "sourceHash", source.hash, "sizeBytes", source.size)
		if value.Truth(req["expectedHash"]) {
			item["expectedHash"] = req["expectedHash"]
		}
		items = append(items, item)
		manifest = append(manifest, obj("ref", source.ref, "sourceHash", source.hash, "exists", source.exists))
		requirements = append(requirements, obj("ref", source.ref, "reason", req["reason"], "required", req["required"], "sourceHash", source.hash))
		reason := source.reason
		if source.exists {
			reason = "optional_context_unread"
			if boolVal(req["required"]) {
				reason = "required_context_unread"
			}
		}
		decision := obj("ref", source.ref, "required", req["required"], "read", false, "category", "excluded", "representation", "none", "reason", reason)
		if source.exists {
			decision["sourceHash"] = source.hash
		}
		decisions = append(decisions, decision)
		if boolVal(req["required"]) {
			increment(summary, "required")
			if source.exists {
				increment(summary, "unread")
			} else {
				increment(summary, "missing")
			}
		}
	}
	revision := str(first(base.task["contextRevision"], trim(plan["contextRevision"])))
	if revision == "" {
		revision = digest(obj("plan", first(plan["relativePath"], plan["title"], ""), "taskId", base.task["id"], "targets", base.task["targets"], "allowedWrites", base.task["allowedWrites"], "requirements", requirements, "verification", base.task["verification"]))
	}
	identity := obj("relativePath", str(plan["relativePath"]), "sessionId", str(plan["sessionId"]), "title", str(plan["title"]))
	key := segment(str(first(plan["sessionId"], "plan")), "plan") + "-" + digest(identity)[:12]
	directory := filepath.Join("execution-context", key, segment(str(base.task["id"]), "task"))
	data, err := s.data(r.Root)
	if err != nil {
		return base, err
	}
	defer data.Close()
	base.packetPath = filepath.Join(data.Root, directory, "packet.json")
	base.receiptPath = filepath.Join(data.Root, directory, "receipt.json")
	base.packetRef = "contextdb:" + filepath.ToSlash(filepath.Join(directory, "packet.json"))
	base.receiptRef = "contextdb:" + filepath.ToSlash(filepath.Join(directory, "receipt.json"))
	task := obj("id", base.task["id"], "title", base.task["title"])
	for _, k := range []string{"targets", "allowedWrites", "interfaces", "verification"} {
		task[k] = base.task[k]
	}
	schemaVersion := float64(0)
	if value.Truth(plan["schemaVersion"]) {
		if n := value.Number(plan["schemaVersion"]); value.Finite(n) {
			schemaVersion = n
		}
	}
	base.packet = obj("schemaVersion", 1, "kind", "contextdb.execution-context-packet", "mode", mode, "generatedAt", s.timestamp(), "contextRevision", revision, "plan", obj("schemaVersion", schemaVersion, "relativePath", str(plan["relativePath"]), "sessionId", str(plan["sessionId"])), "task", task, "items", items, "storage", obj("relativeDir", filepath.ToSlash(directory)), "sourceManifestHash", digest(manifest))
	decisionDigest := digest(obj("mode", mode, "contextRevision", revision, "sourceManifestHash", base.packet["sourceManifestHash"], "decisions", decisions, "summary", summary))
	base.receipt = obj("schemaVersion", 1, "kind", "contextdb.context-receipt", "receiptId", "context-receipt:"+decisionDigest[:24], "mode", mode, "generatedAt", base.packet["generatedAt"], "packetRef", base.packetRef, "contextRevision", revision, "decisionDigest", decisionDigest, "admissionChanged", false, "summary", summary, "decisions", decisions, "included", []map[string]any{}, "degraded", []map[string]any{}, "excluded", decisions, "evidenceBoundary", obj("readEvidenceSource", "none", "brokerVerified", false, "callerAssertionsAccepted", false))
	return base, nil
}
func increment(m map[string]any, key string) {
	n, _ := m[key].(int)
	m[key] = n + 1
}
