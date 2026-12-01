package interception

import (
	"context"
	"fmt"
	"slices"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func oneLine(s string) string {
	u := text16.Units(s)
	out := []uint16{}
	inSpace := false
	for _, c := range u {
		if j.IsSpace(c) {
			if !inSpace {
				out = append(out, ' ')
			}
			inSpace = true
		} else {
			out = append(out, c)
			inSpace = false
		}
	}
	return j.Trim(text16.FromUnits(out))
}
func stringIncludes(haystack, needle string) bool {
	h, n := text16.Units(haystack), text16.Units(needle)
	for offset := 0; offset+len(n) <= len(h); offset++ {
		if slices.Equal(h[offset:offset+len(n)], n) {
			return true
		}
	}
	return false
}
func compactCatalog(result j.Value) (j.Value, error) {
	tools := result.Get("tools")
	compact := j.Arr()
	large := false
	if tools.Kind == j.Array {
		for _, tool := range tools.Items {
			for _, value := range []j.Value{j.First(tool.Get("name"), j.Str("")), j.First(tool.Get("description"), j.Str(""))} {
				if err := value.CheckCoercion(); err != nil {
					return j.Value{}, err
				}
			}
			schema := j.Coalesce(tool.Get("inputSchema"), tool.Get("input_schema"), j.Obj())
			prop := schema.Get("properties")
			names := []string{}
			if prop.Truthy() && (prop.Kind == j.Object || prop.Kind == j.Array) {
				names = prop.Keys()
			}
			required := schema.Get("required")
			req := j.Arr()
			if required.Kind == j.Array {
				for _, x := range required.Items {
					if err := x.CheckCoercion(); err != nil {
						return j.Value{}, err
					}
					req.Items = append(req.Items, j.Str(x.JSString()))
				}
			}
			optional := []string{}
			for _, name := range names {
				included := false
				switch required.Kind {
				case j.Array:
					for _, x := range required.Items {
						if x.Kind == j.String && x.Text == name {
							included = true
							break
						}
					}
				case j.String:
					if required.Truthy() {
						included = stringIncludes(required.Text, name)
					}
				default:
					if required.Truthy() {
						return j.Value{}, fmt.Errorf("(schema?.required || []).includes is not a function")
					}
				}
				if !included {
					optional = append(optional, name)
				}
			}
			notes := tool.Get("safetyNotes")
			if notes.Kind != j.Array {
				notes = tool.Get("safety_notes")
			}
			safety := j.Arr()
			if notes.Kind == j.Array {
				for _, note := range notes.Items {
					if err := note.CheckCoercion(); err != nil {
						return j.Value{}, err
					}
					safety.Items = append(safety.Items, j.Str(note.JSString()))
				}
			}
			mutation := tool.Get("mutation")
			if mutation.Kind == j.String && j.Trim(mutation.Text) != "" {
				safety.Items = append(safety.Items, j.Str(j.Trim(mutation.Text)))
			}
			description := oneLine(j.First(tool.Get("description"), j.Str("")).JSString())
			if unitLen(description) > 180 {
				description = clip(description, 179) + "..."
			}
			compact.Items = append(compact.Items, j.Obj(j.Field("name", j.Str(j.First(tool.Get("name"), j.Str("")).JSString())), j.Field("description", j.Str(description)), j.Field("required", req), j.Field("optional", stringsValue(optional)), j.Field("safety", safety)))
			b, err := j.Stringify(j.Coalesce(tool, j.Obj()), 0)
			if err != nil {
				return j.Value{}, err
			}
			if len(b) > 1024 {
				large = true
			}
		}
	}
	return j.Obj(j.Field("tools", compact), j.Field("fullCatalogRequired", j.Bool(large))), nil
}
func (e *Engine) ToolsList(ctx context.Context, resultJSON []byte, sessionID, host string) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	result, err := j.Parse(resultJSON)
	if err != nil {
		return j.Value{}, err
	}
	compact, err := compactCatalog(result)
	if err != nil {
		return j.Value{}, err
	}
	raw, err := j.Stringify(j.Coalesce(result, j.Obj()), 2)
	if err != nil {
		return j.Value{}, err
	}
	text, err := j.Stringify(compact, 0)
	if err != nil {
		return j.Value{}, err
	}
	ref, err := writeRef(e.config.WorkspaceRoot, sessionID, j.Str(host), "mcp.tools_list", "mcp", string(raw), "", "tools/list", j.Str(""), "compact-tools-catalog", e.config.Now)
	if err != nil {
		return j.Value{}, err
	}
	ratio := 0.0
	if len(raw) > 0 {
		ratio = float64(len(raw)-len(text)) / float64(len(raw))
	}
	packet := j.Obj(j.Field("type", j.Str("aios.mcp_metadata")), j.Field("version", j.Num(1)), j.Field("tools", compact.Get("tools")),
		j.Field("fullCatalogRequired", compact.Get("fullCatalogRequired")), j.Field("refs", j.Arr(ref.pointer())),
		j.Field("metrics", byteMetrics(len(raw), len(text), max(0, len(raw)-len(text)), ratio, "compact-tools-catalog")),
		j.Field("recall", stringsValue([]string{"aios refs read " + ref.id, `aios refs grep "toolName" --ref ` + ref.id})),
		j.Field("safety", j.Obj(j.Field("redacted", j.Bool(false)), j.Field("requires_human", j.Bool(false)))))
	if e.config.Metrics {
		copy := j.Obj(packet.Members...)
		copy.Set("host", j.Str(host))
		copy.Set("source", j.Str("mcp"))
		if err = writeMetrics(e.config.WorkspaceRoot, sessionID, copy, "mcp.tools_list", j.Obj(), ref, e.config.Now); err != nil {
			return j.Value{}, err
		}
	}
	return packet, nil
}
