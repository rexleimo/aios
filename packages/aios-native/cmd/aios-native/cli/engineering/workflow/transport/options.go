package transport

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
)

var valueFlags = map[string]string{
	"review-scope": "scope", "review-target": "target", "review-base": "base",
	"review-parent": "parent", "review-spec": "spec",
	"title": "title", "task": "task", "objective": "objective", "status": "status", "note": "note", "client": "client", "session": "sessionId", "policy-mode": "policyMode", "work-item": "workItem", "source": "source", "message": "message", "explicit-intent": "explicitIntent", "task-id": "taskId", "acceptance": "acceptance", "context": "contextRequirements", "target": "targets", "allow-write": "allowedWrites", "candidate-ref": "candidateRefs", "confirmed-by": "confirmedBy", "kind": "kind", "value": "value", "activation": "activationId", "command-token": "commandToken", "evidence-kind": "evidenceKind", "evidence-ref": "evidenceRef", "testability-file": "testabilityFile", "requirements-file": "requirementsFile", "wayfinder-file": "wayfinderFile", "planning-file": "planningFile", "workspace": "workspaceRoot", "format": "format",
}
var boolFlags = map[string]string{"dry-run": "dryRun", "new-work-item": "newWorkItem", "force": "force", "propose-context": "proposeContext", "confirm-context-candidates": "confirmContextCandidates", "html": "html", "json": "json"}

func Parse(args []string) (string, p.Value, bool, error) {
	sub := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	v := p.Object("client", "all")
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return sub, v, true, nil
		}
	}
	if sub == "task" && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		v.Set("taskId", p.Str(args[0]))
		args = args[1:]
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, inline, present := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if key, ok := boolFlags[name]; ok {
			if present {
				return sub, v, false, fmt.Errorf("option '--%s' does not take a value", name)
			}
			v.Set(key, p.Bool(true))
			continue
		}
		key, ok := valueFlags[name]
		if !ok {
			return sub, v, false, fmt.Errorf("unknown option '%s'", arg)
		}
		value := inline
		if !present {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return sub, v, false, fmt.Errorf("option '--%s' argument missing", name)
			}
			i++
			value = args[i]
		}
		if strings.HasPrefix(name, "review-") {
			declaration := v.Get("reviewDeclaration")
			if p.Has(declaration, key) {
				return sub, v, false, fmt.Errorf("duplicate review option '--%s'", name)
			}
			declaration.Set(key, p.Str(value))
			v.Set("reviewDeclaration", declaration)
		} else if p.Includes("contextRequirements|targets|allowedWrites|candidateRefs", key) {
			list := v.Get(key)
			if list.Kind != p.ArrayKind {
				list = p.Arr()
			}
			list.Items = append(list.Items, p.Str(value))
			v.Set(key, list)
		} else {
			v.Set(key, p.Str(value))
		}
	}
	if v.Get("title").Truthy() {
		v.Set("taskTitle", v.Get("title"))
	}
	if !v.Get("task").Truthy() {
		v.Set("task", v.Get("message"))
	}
	if !v.Get("message").Truthy() {
		v.Set("message", v.Get("task"))
	}
	if v.Get("json").Truthy() && !v.Get("format").Truthy() {
		v.Set("format", p.Str("json"))
	}
	return sub, v, false, nil
}
func Declarations(v p.Value) (p.Value, error) {
	options := p.Obj()
	for _, key := range v.Keys() {
		if !p.Includes("contextRequirements|targets|allowedWrites", key) {
			options.Set(key, v.Get(key))
		}
	}
	for _, entry := range []struct{ key, label string }{{"contextRequirements", "--context"}, {"targets", "--target"}, {"allowedWrites", "--allow-write"}} {
		raw := v.Get(entry.key)
		if raw.Kind != p.ArrayKind {
			continue
		}
		for _, x := range raw.Items {
			if p.Trim(x) == "" {
				return v, fmt.Errorf("%s requires a non-empty value", entry.label)
			}
		}
		raw = p.StringList(raw)
		if len(raw.Items) == 0 {
			continue
		}
		if entry.key == "contextRequirements" {
			out := p.Arr()
			for _, x := range raw.Items {
				start := 0
				if len(x.Text) > 2 && x.Text[1] == ':' {
					start = 2
				}
				index := strings.IndexByte(x.Text[start:], ':')
				ref, reason := x.Text, "Declared via aios plan task"
				if index >= 0 {
					index += start
					ref = x.Text[:index]
					if strings.TrimSpace(x.Text[index+1:]) != "" {
						reason = strings.TrimSpace(x.Text[index+1:])
					}
				}
				if strings.TrimSpace(ref) == "" {
					return v, fmt.Errorf("--context requires a non-empty ref")
				}
				out.Items = append(out.Items, p.Object("ref", strings.TrimSpace(ref), "reason", reason, "required", true))
			}
			raw = out
		}
		options.Set(entry.key, raw)
	}
	return options, nil
}
