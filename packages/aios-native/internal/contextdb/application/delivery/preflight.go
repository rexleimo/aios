package delivery

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func declared(root string, packet j.Value, ref string) bool {
	ref = comparison(workspaceRef(root, ref))
	if ref == "" {
		return false
	}
	for _, target := range array(packet.Get("task").Get("targets")) {
		if comparison(workspaceRef(root, str(target))) == ref {
			return true
		}
	}
	for _, pattern := range array(packet.Get("task").Get("allowedWrites")) {
		p := comparison(workspaceRef(root, str(pattern)))
		if p == "" {
			continue
		}
		var source strings.Builder
		source.WriteByte('^')
		for n := 0; n < len(p); n++ {
			switch p[n] {
			case '*':
				if n+1 < len(p) && p[n+1] == '*' {
					source.WriteString(".*")
					n++
				} else {
					source.WriteString("[^/]*")
				}
			case '?':
				source.WriteString("[^/]")
			default:
				source.WriteString(regexp.QuoteMeta(p[n : n+1]))
			}
		}
		source.WriteByte('$')
		if matched, _ := regexp.MatchString(source.String(), ref); matched {
			return true
		}
	}
	return false
}
func (s Service) preflight(ctx context.Context, root string, packet, receipt, mutationRefs j.Value) (j.Value, error) {
	if root == "" {
		return j.Value{}, fmt.Errorf("evaluateExecutionContextPreflight requires rootDir")
	}
	if str(packet.Get("kind")) != "contextdb.execution-context-packet" {
		return j.Value{}, fmt.Errorf("evaluateExecutionContextPreflight requires an ExecutionContextPacket")
	}
	if str(receipt.Get("kind")) != "contextdb.context-receipt" {
		return j.Value{}, fmt.Errorf("evaluateExecutionContextPreflight requires a ContextReceipt")
	}
	byRef := map[string]j.Value{}
	for _, d := range array(receipt.Get("decisions")) {
		byRef[normalizeRef(str(d.Get("ref")))] = d
	}
	required, mutations := j.Arr(), j.Arr()
	blockReasons := []string{}
	seen := map[string]bool{}
	add := func(reason string) {
		if !seen[reason] {
			seen[reason] = true
			blockReasons = append(blockReasons, reason)
		}
	}
	for _, item := range array(packet.Get("items")) {
		if item.Get("required").Kind != j.Boolean || !item.Get("required").Bool {
			continue
		}
		ref := str(item.Get("ref"))
		current, err := readSource(ctx, root, ref, "", false)
		if err != nil {
			return j.Value{}, err
		}
		read := byRef[normalizeRef(ref)].Get("read").Bool
		expected := strings.ToLower(trim(j.First(item.Get("expectedHash"), item.Get("sourceHash"), j.Str(""))))
		reasons := []string{}
		if !current.exists {
			reasons = append(reasons, "required_context_missing")
		}
		if !read {
			reasons = append(reasons, "required_context_unread")
		}
		if current.exists && expected != "" && current.hash != expected {
			reasons = append(reasons, "required_context_stale")
		}
		for _, reason := range reasons {
			add(reason)
		}
		required.Items = append(required.Items, obj("ref", normalizeRef(ref), "expectedHash", expected, "currentHash", current.hash, "read", read, "reasons", reasons))
	}
	for _, value := range array(mutationRefs) {
		ref := workspaceRef(root, str(value))
		if ref == "" {
			continue
		}
		isDeclared := declared(root, packet, ref)
		mutations.Items = append(mutations.Items, obj("ref", ref, "declared", isDeclared))
		if !isDeclared {
			add("undeclared_target")
		}
	}
	decisionDigest := digest(obj("contextRevision", packet.Get("contextRevision"), "receiptDigest", receipt.Get("decisionDigest"), "required", required, "mutations", mutations, "wouldBlockReasons", blockReasons))
	verdict := "ready"
	if len(blockReasons) > 0 {
		verdict = "warning"
	}
	return obj("schemaVersion", 1, "kind", "contextdb.execution-context-preflight", "mode", "shadow", "verdict", verdict, "wouldBlock", len(blockReasons) > 0, "wouldBlockReasons", blockReasons, "admissionChanged", false, "contextRevision", packet.Get("contextRevision"), "decisionDigest", decisionDigest, "required", required, "mutations", mutations), nil
}
