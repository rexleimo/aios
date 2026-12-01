package delivery

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type packetBase struct {
	packet, receipt                                j.Value
	packetPath, receiptPath, packetRef, receiptRef string
	sources                                        []source
	task                                           j.Value
}

func checkStrings(values ...j.Value) error {
	for _, value := range values {
		if value.Truthy() {
			if err := value.CheckCoercion(); err != nil {
				return &text16.ValueError{Name: "TypeError", Message: err.Error()}
			}
		}
	}
	return nil
}

func checkTask(task j.Value) error {
	if task.Kind == j.Null {
		return &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of null (reading 'id')"}
	}
	for _, key := range []string{"id", "title", "contextRevision"} {
		if err := checkStrings(task.Get(key)); err != nil {
			return err
		}
	}
	for _, key := range []string{"targets", "allowedWrites", "interfaces", "verification"} {
		if err := checkStrings(array(task.Get(key))...); err != nil {
			return err
		}
	}
	for _, item := range array(task.Get("contextRequirements")) {
		if item.Kind == j.Object {
			if err := checkStrings(j.First(item.Get("ref"), item.Get("path")), item.Get("reason"), item.Get("expectedHash")); err != nil {
				return err
			}
			if err := checkStrings(array(item.Get("verification"))...); err != nil {
				return err
			}
		}
	}
	return nil
}

var unsafeSegment = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func segment(value, fallback string) string {
	v := strings.Trim(unsafeSegment.ReplaceAllString(strings.TrimSpace(value), "-"), "-")
	if v == "" {
		return fallback
	}
	return v
}
func stringList(v j.Value) j.Value {
	out := j.Arr()
	seen := map[string]bool{}
	for _, item := range array(v) {
		text := trim(item)
		if text != "" && !seen[text] {
			seen[text] = true
			out.Items = append(out.Items, j.Str(text))
		}
	}
	return out
}
func normalizeTask(v j.Value, index int) j.Value {
	id := trim(j.First(v.Get("id"), j.Str("t"+strconv.Itoa(index+1))))
	out := obj("id", id, "title", trim(j.First(v.Get("title"), j.Str(id))), "contextRevision", trim(v.Get("contextRevision")))
	for _, key := range []string{"targets", "allowedWrites", "interfaces", "verification"} {
		out.Set(key, stringList(v.Get(key)))
	}
	requirements := j.Arr()
	for n, item := range array(v.Get("contextRequirements")) {
		var next j.Value
		if item.Kind == j.String {
			if ref := trim(item); ref != "" {
				next = obj("ref", ref, "reason", "Declared required context", "required", true, "verification", j.Arr())
			}
		} else if item.Kind == j.Object {
			ref := trim(j.First(item.Get("ref"), item.Get("path"), j.Str("")))
			if ref == "" {
				continue
			}
			next = obj("ref", ref, "reason", trim(j.First(item.Get("reason"), j.Str(fmt.Sprintf("Declared context requirement %d", n+1)))), "required", item.Get("required").Kind != j.Boolean || item.Get("required").Bool, "verification", stringList(item.Get("verification")))
			if item.Get("expectedHash").Truthy() {
				next.Set("expectedHash", j.Str(trim(item.Get("expectedHash"))))
			}
		}
		if next.Kind == j.Object {
			requirements.Items = append(requirements.Items, next)
		}
	}
	out.Set("contextRequirements", requirements)
	return out
}
func (s Service) build(ctx context.Context, r ContextRequest) (packetBase, error) {
	base := packetBase{}
	if r.Root == "" {
		return base, fmt.Errorf("buildExecutionContextPacket requires rootDir")
	}
	plan, err := j.Parse(r.Plan)
	if err != nil {
		return base, err
	}
	if plan.Kind != j.Object && plan.Kind != j.Array {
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
	for index, task := range array(plan.Get("tasks")) {
		if err := checkStrings(task.Get("id")); err != nil {
			return base, err
		}
		if str(task.Get("id")) == r.TaskID {
			if err := checkTask(task); err != nil {
				return base, err
			}
			base.task = normalizeTask(task, index)
			found = true
			break
		}
	}
	if !found {
		return base, fmt.Errorf("execution context task not found: %s", r.TaskID)
	}
	if err := checkStrings(plan.Get("title"), plan.Get("relativePath"), plan.Get("sessionId"), plan.Get("schemaVersion")); err != nil {
		return base, err
	}
	if trim(base.task.Get("contextRevision")) == "" {
		if err := checkStrings(plan.Get("contextRevision")); err != nil {
			return base, err
		}
	}
	items, manifest, requirements, decisions := j.Arr(), j.Arr(), j.Arr(), j.Arr()
	summary := obj("required", 0, "read", 0, "unread", 0, "missing", 0)
	for _, requirement := range array(base.task.Get("contextRequirements")) {
		source, err := readSource(ctx, r.Root, str(requirement.Get("ref")), "", false)
		if err != nil {
			return base, err
		}
		base.sources = append(base.sources, source)
		item := obj("ref", source.ref, "reason", requirement.Get("reason"), "required", requirement.Get("required"), "verification", requirement.Get("verification"), "exists", source.exists, "sourceHash", source.hash, "sizeBytes", source.size)
		if requirement.Get("expectedHash").Truthy() {
			item.Set("expectedHash", requirement.Get("expectedHash"))
		}
		items.Items = append(items.Items, item)
		manifest.Items = append(manifest.Items, obj("ref", source.ref, "sourceHash", source.hash, "exists", source.exists))
		requirements.Items = append(requirements.Items, obj("ref", source.ref, "reason", requirement.Get("reason"), "required", requirement.Get("required"), "sourceHash", source.hash))
		reason := source.reason
		if source.exists {
			reason = "optional_context_unread"
			if requirement.Get("required").Bool {
				reason = "required_context_unread"
			}
		}
		decision := obj("ref", source.ref, "required", requirement.Get("required"), "read", false, "category", "excluded", "representation", "none", "reason", reason)
		if source.exists {
			decision.Set("sourceHash", j.Str(source.hash))
		}
		decisions.Items = append(decisions.Items, decision)
		if requirement.Get("required").Bool {
			increment(&summary, "required")
			if source.exists {
				increment(&summary, "unread")
			} else {
				increment(&summary, "missing")
			}
		}
	}
	revision := str(j.First(base.task.Get("contextRevision"), j.Str(trim(plan.Get("contextRevision")))))
	if revision == "" {
		revision = digest(obj("plan", j.First(plan.Get("relativePath"), plan.Get("title"), j.Str("")), "taskId", base.task.Get("id"), "targets", base.task.Get("targets"), "allowedWrites", base.task.Get("allowedWrites"), "requirements", requirements, "verification", base.task.Get("verification")))
	}
	identity := obj("relativePath", str(plan.Get("relativePath")), "sessionId", str(plan.Get("sessionId")), "title", str(plan.Get("title")))
	key := segment(str(j.First(plan.Get("sessionId"), j.Str("plan"))), "plan") + "-" + digest(identity)[:12]
	directory := filepath.Join("execution-context", key, segment(str(base.task.Get("id")), "task"))
	data, err := s.data(r.Root)
	if err != nil {
		return base, err
	}
	defer data.Close()
	base.packetPath = filepath.Join(data.Root, directory, "packet.json")
	base.receiptPath = filepath.Join(data.Root, directory, "receipt.json")
	base.packetRef = "contextdb:" + filepath.ToSlash(filepath.Join(directory, "packet.json"))
	base.receiptRef = "contextdb:" + filepath.ToSlash(filepath.Join(directory, "receipt.json"))
	task := obj("id", base.task.Get("id"), "title", base.task.Get("title"))
	for _, key := range []string{"targets", "allowedWrites", "interfaces", "verification"} {
		task.Set(key, base.task.Get(key))
	}
	schemaVersion := plan.Get("schemaVersion")
	if !schemaVersion.Truthy() {
		schemaVersion = j.Num(0)
	}
	if schemaVersion.Kind != j.Number {
		schemaVersion = j.Num(schemaVersion.JSNumber())
	}
	base.packet = obj("schemaVersion", 1, "kind", "contextdb.execution-context-packet", "mode", mode, "generatedAt", s.timestamp(), "contextRevision", revision, "plan", obj("schemaVersion", schemaVersion, "relativePath", str(plan.Get("relativePath")), "sessionId", str(plan.Get("sessionId"))), "task", task, "items", items, "storage", obj("relativeDir", filepath.ToSlash(directory)), "sourceManifestHash", digest(manifest))
	decisionDigest := digest(obj("mode", mode, "contextRevision", revision, "sourceManifestHash", base.packet.Get("sourceManifestHash"), "decisions", decisions, "summary", summary))
	base.receipt = obj("schemaVersion", 1, "kind", "contextdb.context-receipt", "receiptId", "context-receipt:"+decisionDigest[:24], "mode", mode, "generatedAt", base.packet.Get("generatedAt"), "packetRef", base.packetRef, "contextRevision", revision, "decisionDigest", decisionDigest, "admissionChanged", false, "summary", summary, "decisions", decisions, "included", j.Arr(), "degraded", j.Arr(), "excluded", decisions, "evidenceBoundary", obj("readEvidenceSource", "none", "brokerVerified", false, "callerAssertionsAccepted", false))
	return base, nil
}
func increment(v *j.Value, key string) { v.Set(key, j.Num(v.Get(key).Num+1)) }
