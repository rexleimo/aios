package integrations

import (
	"context"
	"fmt"
	"strings"
	"time"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type HTTPResponse struct {
	Status int
	Text   []byte
}
type HTTP interface {
	Post(context.Context, string, []byte) (HTTPResponse, error)
}

func (s *Service) Probe(ctx context.Context, integration *v.Value) (*v.Value, error) {
	started := s.now().UnixMilli()
	if s.HTTP == nil {
		return v.NewObject(v.Field("status", v.NewString("unavailable")), v.Field("reason", v.NewString("no-fetch-impl"))), nil
	}
	post := func(payload *v.Value) (*v.Value, string) {
		raw, err := payload.Encode("", false)
		if err != nil {
			return nil, err.Error()
		}
		requestCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		response, err := s.HTTP.Post(requestCtx, integration.Get("mcp").Get("url").Text, raw)
		if err != nil {
			if requestCtx.Err() == context.DeadlineExceeded {
				return nil, "timeout"
			}
			return nil, err.Error()
		}
		if response.Status < 200 || response.Status >= 300 {
			return nil, fmt.Sprintf("http-%d", response.Status)
		}
		text := string(response.Text)
		if strings.Contains(text, "data: ") {
			jsonLine := ""
			for _, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(line, "data: ") {
					jsonLine = line[6:]
					break
				}
			}
			text = jsonLine
		}
		parsed, err := v.Parse([]byte(text))
		if err != nil {
			return nil, err.Error()
		}
		return parsed, ""
	}
	init, reason := post(v.NewObject(v.Field("jsonrpc", v.NewString("2.0")), v.Field("id", v.NewNumber(1)), v.Field("method", v.NewString("initialize")), v.Field("params", v.NewObject(v.Field("protocolVersion", v.NewString("2024-11-05")), v.Field("capabilities", v.NewObject()), v.Field("clientInfo", v.NewObject(v.Field("name", v.NewString("aios-integration-doctor")), v.Field("version", v.NewString("1"))))))))
	if reason != "" {
		return v.NewObject(v.Field("status", v.NewString("unreachable")), v.Field("reason", v.NewString(reason)), v.Field("latencyMs", v.NewNumber(float64(s.now().UnixMilli()-started)))), nil
	}
	listed, _ := post(v.NewObject(v.Field("jsonrpc", v.NewString("2.0")), v.Field("id", v.NewNumber(2)), v.Field("method", v.NewString("tools/list"))))
	tools := v.NewArray()
	if rows := listed.Get("result").Get("tools"); rows != nil && rows.Kind == v.Array {
		for _, tool := range rows.Items {
			if name := optional(tool.Get("name")); name != "" {
				tools.Items = append(tools.Items, v.NewString(name))
			}
		}
	}
	missing := v.NewArray()
	for _, expected := range integration.Get("mcp").Get("tools").Items {
		found := false
		for _, actual := range tools.Items {
			found = found || v.Equal(actual, expected)
		}
		if !found {
			missing.Items = append(missing.Items, expected.Clone())
		}
	}
	status := "verified"
	if len(missing.Items) > 0 {
		status = "capability-mismatch"
	}
	return v.NewObject(v.Field("status", v.NewString(status)), v.Field("serverName", v.NewString(optional(init.Get("result").Get("serverInfo").Get("name")))), v.Field("tools", tools), v.Field("missingTools", missing), v.Field("latencyMs", v.NewNumber(float64(s.now().UnixMilli()-started)))), nil
}
