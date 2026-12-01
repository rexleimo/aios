package interception_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	i "github.com/rexleimo/aios/packages/aios-native/internal/interception"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestFullMCPResponsePublicOracleAndFiles(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	cases := []string{
		`{"request":{"jsonrpc":"2.0","id":null,"method":"tools/list"},"response":{"jsonrpc":"2.0","id":null,"extra":{"b":2,"a":1},"result":{"tools":[],"_meta":{"other":{"z":1,"a":2},"aios":"old"},"unknown":[1,2]}},"metrics":{"enabled":true}}`,
		`{"request":{"jsonrpc":"2.0","id":"x","method":"tools/list"},"response":{"jsonrpc":"2.0","id":"x","result":{"tools":[{"name":"fixture","description":"doc","inputSchema":{"type":"object","properties":{"z":{},"2":{},"1":{}},"required":["z"]},"extensions":{"z":1,"a":2}}],"unknown":"\ud800"}},"metrics":{"enabled":true}}`,
		`{"request":{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"fixture"}},"response":{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"Error: fixture at src/a.ts:42"},{"type":"image","mimeType":"image/png","data":"BINARY_SECRET_BODY"},{"type":"audio","mime_type":"audio/wav","data":"BINARY_SECRET_BODY"},{"type":"resource","resource":{"uri":"fixture:1","blob":"BINARY_SECRET_BODY","mimeType":"application/pdf"}},{"type":"custom","payload":"BINARY_SECRET_BODY","some":3}],"structuredContent":{"answer":42},"_meta":{"other":true},"extra":"\udfff"}},"metrics":{"enabled":true},"thresholds":{"minRawBytes":0}}`,
		`{"request":{"id":-0,"method":"tools/call","params":{"name":{"x":1}}},"response":{"id":-0,"result":{"content":[],"isError":true,"_meta":[]}},"metrics":{"enabled":true}}`,
		`{"request":{"id":1,"method":"tools/call","params":{"name":"numeric-wire"}},"response":{"id":1,"unknown":{"z":-0,"2":2,"1":1,"large":1000000000000000128,"over":1e400,"small":1e-7,"lines":"\u2028\u2029"},"result":{"content":[{"type":"text","text":"ok"}],"structuredContent":{"x":-0,"y":1e400,"z":"\ud800"},"_meta":{"other":-0}}},"metrics":{"enabled":true}}`,
	}
	for _, method := range []string{"initialize", "ping", "unknown/method", "tools/list", "tools/call"} {
		for _, result := range []string{`null`, `[]`, `[1]`, `"x"`, `true`, `1`, `{}`, `{"tools":{},"content":null}`} {
			cases = append(cases, fmt.Sprintf(`{"request":{"id":1,"method":%q},"response":{"jsonrpc":"2.0","id":1,"result":%s,"unknown":{"a":1}},"metrics":{"enabled":true}}`, method, result))
		}
	}
	cases = append(cases, `{"request":{"id":1,"method":"tools/list"},"response":{"id":1,"error":{"code":-1,"message":"failed"}},"metrics":{"enabled":true}}`)
	for n, input := range cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			root := t.TempDir()
			input = `{"now":"` + fixedClock + `",` + strings.TrimSpace(input)[1:]
			actual, err := i.Transform(context.Background(), "mcp-response", []byte(input), root)
			if err != nil {
				t.Fatal(err)
			}
			actualFiles := files(t, root)
			for name := range actualFiles {
				if err := os.Remove(filepath.Join(root, name)); err != nil {
					t.Fatal(err)
				}
			}
			expected := oracle(t, []oracleCase{{"mcp-response", input, root}})[0]
			if expected.Error != "" {
				t.Fatal(expected.Error)
			}
			checkJSON(t, actual, expected.ValueJSON)
			if parse(t, string(actual)).Get("result").Get("_meta").Get("aios").Kind != j.Undefined && string(actual) != expected.ValueJSON {
				t.Fatalf("observed wire differs\nGo: %s\nJS: %s", actual, expected.ValueJSON)
			}
			expectedFiles := files(t, root)
			if len(actualFiles) != len(expectedFiles) {
				t.Fatalf("file count Go=%d Node=%d", len(actualFiles), len(expectedFiles))
			}
			for name, body := range expectedFiles {
				if actualFiles[name] != body {
					t.Fatalf("%s differs\nGo: %s\nJS: %s", name, actualFiles[name], body)
				}
				if bytes.Contains([]byte(body), []byte("BINARY_SECRET_BODY")) {
					t.Fatalf("binary body leaked to %s", name)
				}
			}
			value := parse(t, input).Get("response")
			if len(actualFiles) == 0 {
				raw, err := value.RawJSON()
				if err != nil {
					t.Fatal(err)
				}
				if string(raw) != string(actual) {
					t.Fatalf("unobserved response changed: %s", actual)
				}
			}
		})
	}
}

func TestCoercionFailuresMatchPublicExports(t *testing.T) {
	for _, input := range []string{
		`{"request":{"kind":{"toString":null}}}`,
		`{"request":{"kind":"shell","host":[{"toString":1}]}}`,
		`{"request":{"kind":"shell","payload":{"command":{"toString":0}}}}`,
		`{"request":{"kind":"shell","payload":{"exitCode":{"toString":{}}}}}`,
		`{"request":{"kind":"shell"},"thresholds":{"minRawBytes":{"toString":null}}}`,
	} {
		differential(t, "tool-result", input, false)
	}
	for _, input := range []string{
		`{"raw":{"toString":null}}`,
		`{"raw":"error", "thresholds":{"maxErrorLines":{"toString":0}}}`,
		`{"raw":"ok", "thresholds":{"maxKeyLines":{"toString":0}}}`,
		`{"raw":"ok", "thresholds":{"maxSummaryLines":{"toString":0}}}`,
		`{"raw":"  ","exitCode":{"toString":null}}`,
		`{"raw":"", "thresholds":{"maxErrorLines":{"toString":0}}}`,
		`{"raw":"ok\ndone", "thresholds":{"maxSummaryLines":"1e400"}}`,
		`{"raw":"ok\ndone", "thresholds":{"maxSummaryLines":"infinity"}}`,
		`{"raw":"ok\ndone", "thresholds":{"maxSummaryLines":"0x1000000000000000000000000"}}`,
	} {
		differential(t, "shrink", input, false)
	}
	for _, input := range []string{
		`{"result":{"tools":[{"name":{"toString":null}}]}}`,
		`{"result":{"tools":[{"inputSchema":{"required":[{"toString":null}]}}]}}`,
		`{"result":{"tools":[{"safetyNotes":[{"toString":null}]}]}}`,
	} {
		differential(t, "tools-list", input, false)
	}
	for _, input := range []string{
		`{"result":{"content":[{"type":"text","text":{"toString":null}}]}}`,
		`{"result":{"content":[{"type":{"toString":null}}]}}`,
		`{"result":{"content":[{"type":"image","mimeType":{"toString":null}}]}}`,
	} {
		differential(t, "observe-tool-call", input, false)
	}
	// Value copies do not mutate a parent's cached original token.
	v := parse(t, `{"a":1}`)
	copy := v
	copy.Set("a", j.Num(2))
	if v.Get("a").Num != 1 {
		t.Fatal("Set mutated another Value")
	}
}
