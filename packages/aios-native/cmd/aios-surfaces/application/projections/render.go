package projections

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

const Begin = "<!-- AIOS NATIVE BEGIN -->"
const End = "<!-- AIOS NATIVE END -->"

type Operation struct {
	Kind, TargetPath string
	Content          *v.Value
}
type Repair struct{ ForceReplaceManagedFiles, ResetInvalidJSON bool }
type Rendered struct {
	Text   string
	Remove bool
	Status string
}

func HasManaged(text string) (bool, error) {
	text = strings.TrimSpace(text)
	begin, end := strings.Contains(text, Begin), strings.Contains(text, End)
	if begin != end {
		return false, fmt.Errorf("malformed managed markdown block")
	}
	return begin && end, nil
}
func trimEnd(text string) string { return strings.TrimRightFunc(text, unicode.IsSpace) }
func stripBlock(text string) string {
	rows := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := []string{}
	skip := false
	for _, row := range rows {
		switch strings.TrimSpace(row) {
		case Begin:
			skip = true
			continue
		case End:
			skip = false
			continue
		}
		if !skip {
			out = append(out, row)
		}
	}
	return trimEnd(strings.Join(out, "\n"))
}
func wrap(body string) string { return Begin + "\n" + strings.TrimSpace(body) + "\n" + End + "\n" }
func equivalent(left, right *v.Value) bool {
	missing := func(value *v.Value) bool { return value == nil || value.Kind == v.Undefined }
	if missing(left) || missing(right) {
		return missing(left) && missing(right)
	}
	a, errA := left.Encode("", false)
	b, errB := right.Encode("", false)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}
func objectText(text, file string) (*v.Value, error) {
	if strings.TrimSpace(text) == "" {
		return v.NewObject(), nil
	}
	parsed, err := v.Parse([]byte(strings.TrimSpace(text)))
	if err != nil {
		return nil, err
	}
	if parsed.Kind != v.Object {
		return nil, fmt.Errorf("expected JSON object for %s", file)
	}
	return parsed, nil
}
func merge(existing, fragment *v.Value, defaults bool) *v.Value {
	next := existing.Clone()
	for _, key := range fragment.Keys() {
		value, previous := fragment.Get(key), next.Get(key)
		if previous == nil {
			next.Set(key, value.Clone())
			continue
		}
		if previous.Kind == v.Object && value.Kind == v.Object {
			next.Set(key, merge(previous, value, defaults))
		} else if !defaults && previous.Kind == v.Array && value.Kind == v.Array {
			array := previous.Clone()
			for _, item := range value.Items {
				found := false
				for _, prior := range array.Items {
					found = found || equivalent(prior, item)
				}
				if !found {
					array.Items = append(array.Items, item.Clone())
				}
			}
			next.Set(key, array)
		} else if !defaults {
			next.Set(key, value.Clone())
		}
	}
	return next
}

func ownedHook(event string, group, source *v.Value, uninstall bool) bool {
	if uninstall && equivalent(group, source) {
		return true
	}
	cmd := source.Get("hooks").Get("0").Get("command")
	if event != "UserPromptSubmit" || cmd == nil || !strings.HasSuffix(cmd.Text, `" client-hook codex`) {
		return false
	}
	legacy := group.Get("hooks").Get("0").Get("command")
	if legacy == nil || legacy.Kind != v.String {
		return false
	}
	expect := strings.Replace(strings.Replace(cmd.Text, `node "`, "node ", 1), `" client-hook codex`, " plan hook-user-prompt --client codex", 1)
	return strings.ReplaceAll(legacy.Text, `\`, "/") == expect && equivalent(group, v.NewObject(v.Field("hooks", v.NewArray(
		v.NewObject(v.Field("type", v.NewString("command")), v.Field("command", legacy.Clone()))))))
}

func stripHookGroups(next, content *v.Value, uninstall bool) {
	hooks, wanted := next.Get("hooks"), content.Get("hooks")
	if hooks == nil || wanted == nil || len(hooks.Keys()) == 0 {
		return
	}
	for _, event := range wanted.Keys() {
		arr := hooks.Get(event)
		if arr == nil || arr.Kind != v.Array || len(arr.Items) == 0 {
			continue
		}
		keep := arr.Items[:0]
		for _, group := range arr.Items {
			owned := false
			for _, src := range wanted.Get(event).Items {
				owned = owned || ownedHook(event, group, src, uninstall)
			}
			if !owned {
				keep = append(keep, group)
			}
		}
		arr.Items = keep
		if len(keep) == 0 {
			hooks.Delete(event)
		}
	}
	if len(hooks.Keys()) == 0 {
		next.Delete("hooks")
	}
}

func Render(previous string, exists bool, operation Operation, uninstall bool, repair Repair) (Rendered, error) {
	if result, handled, err := renderCanonical(previous, exists, operation, uninstall); handled {
		return result, err
	}
	result := Rendered{Text: previous, Status: "reused"}
	kind, file := operation.Kind, operation.TargetPath
	content := operation.Content
	if content == nil {
		content = v.NewObject()
	}
	managed, managedErr := HasManaged(previous)
	if uninstall {
		if !exists && previous == "" {
			return result, nil
		}
		switch kind {
		case "markdown-block":
			if managedErr != nil {
				return result, managedErr
			}
			if !managed {
				return result, nil
			}
			result.Text = stripBlock(strings.TrimSpace(previous))
			if result.Text != "" {
				result.Text += "\n"
			}
			result.Remove = result.Text == ""
		case "managed-file", "managed-exact-file":
			if managedErr != nil {
				return result, managedErr
			}
			if !managed {
				return result, nil
			}
			result.Text = ""
			result.Remove = true
		default:
			parsed, err := objectText(previous, file)
			if err != nil {
				return result, err
			}
			next := parsed.Clone()
			if kind == "json-top-level-merge" {
				stripHookGroups(next, content, true)
				if equivalent(next, parsed) {
					return result, nil
				}
			} else if kind == "json-default-merge" {
				for _, key := range content.Keys() {
					if equivalent(next.Get(key), content.Get(key)) {
						next.Delete(key)
					}
				}
				if equivalent(next, parsed) {
					return result, nil
				}
			} else {
				if parsed.Get("aiosNative") == nil {
					return result, nil
				}
				next.Delete("aiosNative")
			}
			if len(next.Keys()) == 0 {
				result.Text = ""
				result.Remove = true
			} else {
				raw, err := next.Encode("  ", false)
				if err != nil {
					return result, err
				}
				result.Text = string(raw) + "\n"
			}
		}
		result.Status = "removed"
		return result, nil
	}
	switch kind {
	case "markdown-block":
		if managedErr != nil {
			return result, managedErr
		}
		base := strings.TrimSpace(previous)
		if managed {
			base = stripBlock(base)
		}
		result.Text = wrap(content.CoerceString())
		if base != "" {
			result.Text = base + "\n\n" + result.Text
		}
	case "managed-file", "managed-exact-file":
		if previous != "" {
			if managedErr != nil && !repair.ForceReplaceManagedFiles {
				return result, fmt.Errorf("malformed managed block: %s", filepath.Base(file))
			}
			if !managed && !repair.ForceReplaceManagedFiles {
				return result, fmt.Errorf("unmanaged conflict: %s", filepath.Base(file))
			}
		}
		result.Text = wrap(content.CoerceString())
		if kind == "managed-exact-file" {
			result.Text = trimEnd(strings.ReplaceAll(content.CoerceString(), "\r\n", "\n")) + "\n"
		}
	case "json-merge", "json-top-level-merge", "json-default-merge":
		parsed, err := objectText(previous, file)
		if err != nil {
			if !repair.ResetInvalidJSON {
				return result, fmt.Errorf("invalid json: %s", filepath.Base(file))
			}
			parsed = v.NewObject()
		}
		if kind == "json-merge" {
			parsed.Set("aiosNative", content.Clone())
		} else {
			if kind == "json-top-level-merge" {
				stripHookGroups(parsed, content, false)
			}
			parsed = merge(parsed, content, kind == "json-default-merge")
		}
		raw, err := parsed.Encode("  ", false)
		if err != nil {
			return result, err
		}
		result.Text = string(raw) + "\n"
	default:
		return result, fmt.Errorf("unsupported native operation: %s", kind)
	}
	compare := kind != "managed-file" && kind != "managed-exact-file" || managed
	if compare && strings.ReplaceAll(previous, "\r\n", "\n") == strings.ReplaceAll(result.Text, "\r\n", "\n") {
		return result, nil
	}
	result.Status = "installed"
	if exists {
		result.Status = "updated"
	}
	return result, nil
}

// Selection priority comes from shared.mjs AGENTS_MD_COWRITERS. This function
// receives the declared eligible writers; it never infers ownership from a path.
func SharedInstructionWinner(selected, eligible []string) string {
	set := map[string]bool{}
	for _, client := range selected {
		set[client] = true
	}
	priority := []string{"codex", "opencode", "grok"}
	for _, client := range eligible {
		if client != "codex" && client != "opencode" && client != "grok" {
			priority = append(priority, client)
		}
	}
	for _, client := range priority {
		if set[client] {
			for _, allowed := range eligible {
				if client == allowed {
					return client
				}
			}
		}
	}
	return ""
}
