package delivery

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

func declared(root string, packet map[string]any, ref string) bool {
	ref = comparison(workspaceRef(root, ref))
	if ref == "" {
		return false
	}
	task := get(packet, "task")
	for _, target := range array(get(task, "targets")) {
		if comparison(workspaceRef(root, str(target))) == ref {
			return true
		}
	}
	for _, pattern := range array(get(task, "allowedWrites")) {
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
func (s Service) preflight(ctx context.Context, root string, packet, receipt map[string]any, mutationRefs any) (map[string]any, error) {
	if root == "" {
		return nil, fmt.Errorf("evaluateExecutionContextPreflight requires rootDir")
	}
	if str(packet["kind"]) != "contextdb.execution-context-packet" {
		return nil, fmt.Errorf("evaluateExecutionContextPreflight requires an ExecutionContextPacket")
	}
	if str(receipt["kind"]) != "contextdb.context-receipt" {
		return nil, fmt.Errorf("evaluateExecutionContextPreflight requires a ContextReceipt")
	}
	byRef := map[string]map[string]any{}
	for _, item := range array(receipt["decisions"]) {
		if d, ok := item.(map[string]any); ok {
			byRef[normalizeRef(str(d["ref"]))] = d
		}
	}
	required := []map[string]any{}
	mutations := []map[string]any{}
	blockReasons := []string{}
	seen := map[string]bool{}
	add := func(reason string) {
		if !seen[reason] {
			seen[reason] = true
			blockReasons = append(blockReasons, reason)
		}
	}
	for _, rawItem := range array(packet["items"]) {
		item, ok := rawItem.(map[string]any)
		if !ok || !boolVal(item["required"]) {
			continue
		}
		ref := str(item["ref"])
		current, err := readSource(ctx, root, ref, "", false)
		if err != nil {
			return nil, err
		}
		read := boolVal(byRef[normalizeRef(ref)]["read"])
		expected := strings.ToLower(trim(first(item["expectedHash"], item["sourceHash"], "")))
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
		required = append(required, obj("ref", normalizeRef(ref), "expectedHash", expected, "currentHash", current.hash, "read", read, "reasons", reasons))
	}
	for _, v := range array(mutationRefs) {
		ref := workspaceRef(root, str(v))
		if ref == "" {
			continue
		}
		isDeclared := declared(root, packet, ref)
		mutations = append(mutations, obj("ref", ref, "declared", isDeclared))
		if !isDeclared {
			add("undeclared_target")
		}
	}
	decisionDigest := digest(obj("contextRevision", packet["contextRevision"], "receiptDigest", receipt["decisionDigest"], "required", required, "mutations", mutations, "wouldBlockReasons", blockReasons))
	verdict := "ready"
	if len(blockReasons) > 0 {
		verdict = "warning"
	}
	return obj("schemaVersion", 1, "kind", "contextdb.execution-context-preflight", "mode", "shadow", "verdict", verdict, "wouldBlock", len(blockReasons) > 0, "wouldBlockReasons", blockReasons, "admissionChanged", false, "contextRevision", packet["contextRevision"], "decisionDigest", decisionDigest, "required", required, "mutations", mutations), nil
}
