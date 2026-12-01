package interception

import (
	"context"
	"sort"
	"strconv"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// mcpResponse is the single owner of method/shape checks and metadata attachment
// for full JSON-RPC responses. Unobserved responses retain their original bytes.
func (e *Engine) mcpResponse(ctx context.Context, frame j.Value) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	request, response := frame.Get("request"), frame.Get("response")
	if response.Kind == j.Undefined {
		response = j.Value{Kind: j.Null}
	}
	method := request.Get("method")
	result := response.Get("result")
	if response.Kind != j.Object || result.Kind != j.Object || method.Kind != j.String {
		return response.RawJSON()
	}
	if request.Get("id").Kind == j.Undefined {
		return response.RawJSON()
	}
	if !(method.Text == "tools/list" && result.Get("tools").Kind == j.Array || method.Text == "tools/call" && result.Get("content").Kind == j.Array) {
		return response.RawJSON()
	}
	session, host := j.Coalesce(frame.Get("sessionId"), j.Str("default")), j.Coalesce(frame.Get("host"), j.Str("generic-mcp"))
	for _, v := range []j.Value{session, host} {
		if err := v.CheckCoercion(); err != nil {
			return nil, err
		}
	}
	resultJSON, err := result.RawJSON()
	if err != nil {
		return nil, err
	}
	var packet j.Value
	if method.Text == "tools/list" {
		packet, err = e.ToolsList(ctx, resultJSON, session.JSString(), host.JSString())
	} else {
		text, observationErr := observe(result)
		if observationErr != nil {
			return nil, observationErr
		}
		tool := j.First(request.Get("params").Get("name"), j.Str(""))
		if err := tool.CheckCoercion(); err != nil {
			return nil, err
		}
		requestValue := j.Obj(j.Field("kind", j.Str("mcp.tools_call")), j.Field("host", host), j.Field("sessionId", session),
			j.Field("cwd", j.Str(e.config.WorkspaceRoot)), j.Field("payload", j.Obj(j.Field("toolName", j.Str(tool.JSString())), j.Field("output", j.Str(text)), j.Field("exitCode", j.Num(0)))),
			j.Field("metadata", j.Obj(j.Field("originalMethod", method))))
		body, encodeErr := j.Stringify(requestValue, 0)
		if encodeErr != nil {
			return nil, encodeErr
		}
		packet, err = e.Intercept(ctx, body)
	}
	if err != nil {
		return nil, err
	}
	packetJSON, err := j.Stringify(packet, 0)
	if err != nil {
		return nil, err
	}
	attached, err := AttachMetadata(resultJSON, packetJSON)
	if err != nil {
		return nil, err
	}
	newResult, err := j.Parse(attached)
	if err != nil {
		return nil, err
	}
	response = j.Obj(response.Members...)
	response.Set("result", newResult)
	return j.Stringify(response, 0)
}

func ObserveToolCall(resultJSON []byte) (string, error) {
	v, e := j.Parse(resultJSON)
	if e != nil {
		return "", e
	}
	return observe(v)
}
func observe(v j.Value) (string, error) {
	content := v.Get("content")
	if content.Kind != j.Array {
		return "[MCP result without observable content]", nil
	}
	parts := []string{}
	for _, block := range content.Items {
		text, err := describe(block)
		if err != nil {
			return "", err
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n"), nil
}
func describe(block j.Value) (string, error) {
	if block.Kind != j.Object {
		return "[unknown MCP content block]", nil
	}
	kind := block.Get("type")
	if kind.Kind == j.String {
		switch kind.Text {
		case "text":
			text := j.Coalesce(block.Get("text"), j.Str(""))
			if err := text.CheckCoercion(); err != nil {
				return "", err
			}
			return text.JSString(), nil
		case "image", "audio":
			return descriptor(kind.Text, j.First(block.Get("mimeType"), block.Get("mime_type")), block.Get("data"), j.Str(""))
		case "resource":
			r := block.Get("resource")
			if r.Kind != j.Object {
				r = j.Obj()
			}
			return descriptor("resource", j.First(r.Get("mimeType"), r.Get("mime_type")), j.First(r.Get("blob"), r.Get("data")), r.Get("uri"))
		}
	}
	keys := []string{}
	for _, k := range block.Keys() {
		switch k {
		case "type", "base64", "blob", "data", "payload":
		default:
			keys = append(keys, k)
		}
	}
	// Array.sort compares UTF-16 code units rather than UTF-8 bytes.
	sort.Slice(keys, func(a, b int) bool {
		x, y := text16.Units(keys[a]), text16.Units(keys[b])
		for i := 0; i < len(x) && i < len(y); i++ {
			if x[i] != y[i] {
				return x[i] < y[i]
			}
		}
		return len(x) < len(y)
	})
	joined := strings.Join(keys, ",")
	if joined == "" {
		joined = "none"
	}
	kind = j.First(kind, j.Str("unknown"))
	if err := kind.CheckCoercion(); err != nil {
		return "", err
	}
	return "[" + kind.JSString() + " content keys=" + joined + "]", nil
}
func descriptor(kind string, mime, data, uri j.Value) (string, error) {
	for _, value := range []j.Value{mime, uri} {
		if err := value.CheckCoercion(); err != nil {
			return "", err
		}
	}
	parts := []string{kind}
	if mime.Truthy() {
		parts = append(parts, mime.JSString())
	}
	if uri.Truthy() {
		parts = append(parts, uri.JSString())
	}
	n := 0
	if data.Kind == j.String {
		n = len(text16.UTF8(data.Text))
	}
	parts = append(parts, strconv.Itoa(n)+" bytes")
	return "[" + strings.Join(parts, " ") + "]", nil
}

// AttachMetadata preserves original JSON value tokens, including unknown and
// binary fields. Non-record results pass through verbatim, matching the relay.
func AttachMetadata(resultJSON, packetJSON []byte) ([]byte, error) {
	result, err := j.Parse(resultJSON)
	if err != nil {
		return nil, err
	}
	if result.Kind != j.Object {
		return append([]byte(nil), resultJSON...), nil
	}
	packet, err := j.Parse(packetJSON)
	if err != nil {
		return nil, err
	}
	meta := result.Get("_meta")
	if meta.Kind != j.Object {
		meta = j.Obj()
	} else {
		meta = j.Obj(meta.Members...)
	}
	meta.Set("aios", packet)
	encoded, err := rawObject(meta)
	if err != nil {
		return nil, err
	}
	meta, err = j.Parse(encoded)
	if err != nil {
		return nil, err
	}
	result = j.Obj(result.Members...)
	result.Set("_meta", meta)
	return rawObject(result)
}
func rawObject(v j.Value) ([]byte, error) {
	var out strings.Builder
	out.WriteByte('{')
	for i, k := range v.Keys() {
		if i > 0 {
			out.WriteByte(',')
		}
		key, e := text16.Quote(k)
		if e != nil {
			return nil, e
		}
		out.Write(key)
		out.WriteByte(':')
		x := v.Get(k)
		b, err := x.RawJSON()
		if err != nil {
			return nil, err
		}
		out.Write(b)
	}
	out.WriteByte('}')
	return []byte(out.String()), nil
}
