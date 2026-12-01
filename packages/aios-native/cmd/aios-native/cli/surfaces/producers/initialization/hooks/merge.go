// Package hooks owns the original init hook-list migration and JSON rendering.
package hooks

import (
	"fmt"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Commands struct{ SaveGuard, Rewrite, Offload string }
type Result struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}
type TypeError struct{ Message string }

func (e *TypeError) Error() string { return e.Message }
func (e *TypeError) Name() string  { return "TypeError" }

type match struct {
	entry, hook     int
	command, schema string
}

func text(value *v.Value) string {
	if !value.Truthy() {
		return ""
	}
	return value.CoerceString()
}
func object(value *v.Value) bool {
	return value != nil && (value.Kind == v.Object || value.Kind == v.Array)
}
func spread(value *v.Value) *v.Value {
	out := v.NewObject()
	for _, key := range value.Keys() {
		out.Set(key, value.Get(key).Clone())
	}
	return out
}
func matches(role, command, wanted string) bool {
	if command == wanted {
		return true
	}
	switch role {
	case "save-guard":
		return strings.Contains(command, "ctx-agent.mjs") && (strings.Contains(command, "--save-guard") || strings.Contains(command, "--checkpoint-status") || strings.Contains(command, "checkpoint-status completed"))
	case "rewrite":
		return strings.Contains(command, "aios-rewrite.sh")
	case "offload":
		return strings.Contains(command, "internal offload capture")
	}
	return false
}
func find(list *v.Value, role, wanted string) *match {
	if list == nil || list.Kind != v.Array {
		return nil
	}
	for i, entry := range list.Items {
		if !object(entry) {
			continue
		}
		if command := text(entry.Get("command")); matches(role, command, wanted) {
			return &match{i, -1, command, "top-level"}
		}
		if nested := entry.Get("hooks"); nested != nil && nested.Kind == v.Array {
			for j, hook := range nested.Items {
				if object(hook) {
					if command := text(hook.Get("command")); matches(role, command, wanted) {
						return &match{i, j, command, "nested"}
					}
				}
			}
		}
	}
	return nil
}
func elements(value *v.Value) ([]*v.Value, error) {
	if value.Kind == v.Array {
		return append([]*v.Value{}, value.Items...), nil
	}
	if value.Kind == v.String {
		units := text16.Units(value.Text)
		out := []*v.Value{}
		for i := 0; i < len(units); i++ {
			end := i + 1
			if units[i] >= 0xd800 && units[i] <= 0xdbff && end < len(units) && units[end] >= 0xdc00 && units[end] <= 0xdfff {
				end++
			}
			out = append(out, v.NewString(text16.FromUnits(units[i:end])))
			i = end - 1
		}
		return out, nil
	}
	return nil, &TypeError{"hooks is not iterable"}
}
func hookEntry(agent, command, matcher string) *v.Value {
	if agent == "claude" {
		return v.NewObject(v.Field("matcher", v.NewString(matcher)), v.Field("hooks", v.NewArray(v.NewObject(v.Field("type", v.NewString("command")), v.Field("command", v.NewString(command))))))
	}
	return v.NewObject(v.Field("matcher", v.NewString("")), v.Field("command", v.NewString(command)))
}
func upsert(list *v.Value, agent, command, role, matcher string) (*v.Value, string, error) {
	if !list.Truthy() {
		list = v.NewArray()
	}
	existing := find(list, role, command)
	if existing == nil {
		items, err := elements(list)
		if err != nil {
			return nil, "", err
		}
		return v.NewArray(append(items, hookEntry(agent, command, matcher))...), "add", nil
	}
	upgrade := agent == "claude" && existing.schema != "nested"
	if existing.command == command && !upgrade {
		return list, "skip", nil
	}
	items, err := elements(list)
	if err != nil {
		return nil, "", err
	}
	entry := items[existing.entry]
	if agent == "claude" {
		if existing.hook >= 0 {
			nested := entry.Get("hooks").Clone()
			hook := spread(nested.Items[existing.hook])
			kind := hook.Get("type")
			if !kind.Truthy() {
				kind = v.NewString("command")
			}
			hook.Set("type", kind.Clone())
			hook.Set("command", v.NewString(command))
			nested.Items[existing.hook] = hook
			next := spread(entry)
			if matcher != "" {
				next.Set("matcher", v.NewString(matcher))
			}
			next.Set("hooks", nested)
			items[existing.entry] = next
		} else {
			items[existing.entry] = hookEntry(agent, command, matcher)
		}
	} else {
		next := spread(entry)
		next.Set("command", v.NewString(command))
		items[existing.entry] = next
	}
	return v.NewArray(items...), "update", nil
}

// Render is the complete source list-merging algorithm. It receives command
// data, not a business verdict. Service.Apply fences writes behind real runtime
// resolution and artifact authentication; source-oracle tests can render exact
// historical commands without installing or executing legacy Node business CLI.
func Render(previous []byte, agent string, commands Commands, dry bool) ([]byte, Result, error) {
	result := Result{}
	if agent != "claude" && agent != "gemini" {
		return nil, result, nil
	}
	settings, err := v.Parse(previous)
	if err != nil {
		settings = v.NewObject()
	}
	if settings == nil || settings.Kind == v.Null {
		return nil, result, &TypeError{"Cannot read properties of null (reading 'hooks')"}
	}
	hooks := settings.Get("hooks")
	if !hooks.Truthy() {
		hooks = v.NewObject()
	}
	stop, stopAction, err := upsert(hooks.Get("Stop"), agent, commands.SaveGuard, "save-guard", "")
	if err != nil {
		return nil, result, err
	}
	pre, post := hooks.Get("PreToolUse"), hooks.Get("PostToolUse")
	preAction, postAction := "skip", "skip"
	if commands.Rewrite != "" {
		pre, preAction, err = upsert(pre, agent, commands.Rewrite, "rewrite", "Bash")
		if err != nil {
			return nil, result, err
		}
	}
	if commands.Offload != "" {
		post, postAction, err = upsert(post, agent, commands.Offload, "offload", "")
		if err != nil {
			return nil, result, err
		}
	}
	action := "skip"
	for _, a := range []string{stopAction, preAction, postAction} {
		if a == "update" {
			action = "update"
			break
		}
		if a == "add" {
			action = "add"
		}
	}
	if action == "skip" {
		result.Action = "skip"
		result.Reason = "save guard, command rewrite, and offload hooks already present"
		return nil, result, nil
	}
	if dry {
		result.Action = "would-add"
		verb := "would add"
		if action == "update" {
			result.Action = "would-update"
			verb = "would update"
		}
		result.Reason = verb + " hooks: Stop=" + commands.SaveGuard
		if commands.Rewrite != "" {
			result.Reason += "; PreToolUse=" + commands.Rewrite
		}
		if commands.Offload != "" {
			result.Reason += "; PostToolUse=" + commands.Offload
		}
		return nil, result, nil
	}
	if settings.Kind != v.Object && settings.Kind != v.Array {
		kind := "number"
		if settings.Kind == v.String {
			kind = "string"
		}
		if settings.Kind == v.Boolean {
			kind = "boolean"
		}
		return nil, result, &TypeError{fmt.Sprintf("Cannot create property 'hooks' on %s '%s'", kind, settings.CoerceString())}
	}
	next := spread(hooks)
	next.Set("Stop", stop)
	if commands.Rewrite != "" {
		next.Set("PreToolUse", pre)
	}
	if commands.Offload != "" {
		next.Set("PostToolUse", post)
	}
	settings.Set("hooks", next)
	raw, err := settings.Encode("  ", false)
	if err != nil {
		return nil, result, err
	}
	result.Action = "added"
	result.Reason = "hooks added for auto-save/rewrite/offload"
	if action == "update" {
		result.Action = "updated"
		result.Reason = "hooks updated for auto-save/rewrite/offload"
	}
	return append(raw, '\n'), result, nil
}
