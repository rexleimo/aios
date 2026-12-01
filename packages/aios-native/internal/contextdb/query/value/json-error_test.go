package value_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestJSONErrorPublicNodeDifferential(t *testing.T) {
	type input struct{ Name, Raw string }
	var cases []input
	seen := map[string]bool{}
	add := func(name, raw string) {
		if !seen[raw] {
			cases = append(cases, input{name, raw})
			seen[raw] = true
		}
	}
	for i, number := range []string{
		"00", "01", "-01", "00.1", "0x1", "1.", "1.e2", "1..", "1e", "1E", "1e+", "1e-", "1E+",
		"1e--1", "1e+e", "1e.", "-", "-.1", "-e1", "--1", "- 1", "+1",
		"0", "-0", "12", "-1.25", "0.01", "1e2", "1E-2", "1e+2", "1e01",
	} {
		for _, frame := range []struct{ name, prefix, suffix string }{
			{"top", "", ""}, {"object", `{"n":`, "}"}, {"array", "[", "]"},
			{"utf16-multiline", "{\"𰀀\":\"😀\",\r\n \"n\": [\n\t", "]}"},
		} {
			name := fmt.Sprintf("number-%02d/%s", i, frame.name)
			add(name, frame.prefix+number+frame.suffix)
			add(name+"/eof", frame.prefix+number)
			add(name+"/space", frame.prefix+number+" \n"+frame.suffix)
		}
	}
	for i, raw := range []string{
		"", " \t\r\n", "{bad", `{"a":1,wrong:2}`, `{"a" 1}`, `{"a":1 nope}`, `[1 nope]`, `{"a":`, "invalid",
		`[1 2]`, `[0 1]`, `{"a":0 1}`, `"a"1`, `"a"01`, `"a0"1`, `true1`, `null01`, `true false`, `{}[]`, `[]0`,
		`{"active":tru}`, `{"active":"file",}`, `[1,]`, `{"active":undefined}`, "{\"active\":\"file\"\n\"x\":2}",
		`{"a":"\q"}`, `{"a":"\u12x4"}`, `"\uD800\q"`, `"\uDC00" false`, "\"a\nb\"", "\"a\tb\"", "\"a\rb\"",
		`"1.`, `{"s":"1e+`, `"-`, `"\`, `"\u12`, `tru`, `fals`, `nul`,
		"{\"𰀀\":\"😀\",\n \"s\":\"\\q\"}", `{"long long long property":tru}`, `{"long long long property":"\q"}`,
		`null`, `false`, `"\uD800"`, `"\uDC00"`, `"\uD800\uDC00"`, `{"numbers":[0,-0,1.25,2e3]}`, "\n[true, false, null]\t",
	} {
		add(fmt.Sprintf("control-%02d", i), raw)
	}
	// Generate inputs from valid documents, not diagnostic grammar. Every proper
	// UTF-16 prefix is judged by the real Node parser below, including cuts inside
	// supplementary text and escapes. Completed documents remain positive controls.
	for _, doc := range []struct{ name, raw string }{
		{"empty-object", `{}`},
		{"property-key", `{"key":0}`},
		{"object-comma", `{"a":1,"b":2}`},
		{"nested", `{"outer":{"inner":{},"more":[1,{"flag":true}]},"tail":null}`},
		{"array", `[{},[],{"x":1},false,null]`},
		{"string-escapes", `{"s":"quote\" slash\\ line\n tab\t unicode\u0041"}`},
		{"numbers", `{"n":-12.5e+03,"zero":0}`},
		{"literals", `{"t":true,"f":false,"n":null}`},
		{"multiline", "{\r\n \"a\": 1,\n \"b\": [false, {\"c\": null}]\n}"},
		{"non-bmp", `{"𰀀":"😀","tail":0}`},
		{"escaped-surrogates", `{"high":"\uD800","low":"\uDFFF","pair":"\uD83D\uDE00"}`},
		{"top-string", `"hi\u0041😀"`},
		{"top-number", `-12.5e+3`},
		{"top-literal", `true`},
		{"outer-whitespace", " \t{\r\n\"key\": [1, 2]}\n"},
	} {
		units := text16.Units(doc.raw)
		for end := 0; end < len(units); end++ {
			add(fmt.Sprintf("prefix-%s/units-%03d-of-%03d", doc.name, end, len(units)), text16.FromUnits(units[:end]))
		}
		add("complete-"+doc.name, doc.raw)
	}
	raw := make([]string, len(cases))
	for i := range cases {
		raw[i] = cases[i].Raw
	}
	request, err := text16.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `
import fs from 'node:fs';
const results = JSON.parse(fs.readFileSync(0, 'utf8')).map(raw => {
  try { JSON.parse(raw); return { ok: true }; }
  catch (error) { return { ok: false, message: error.message }; }
});
process.stdout.write(JSON.stringify({ node: process.version, results }));
`)
	cmd.Stdin = bytes.NewReader(request)
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("actual Node JSON.parse: %v; context=%v; output=%s", err, ctx.Err(), output)
	}
	var expected struct {
		Node    string
		Results []struct {
			OK      bool
			Message string
		}
	}
	if err := text16.Unmarshal(output, &expected); err != nil || len(expected.Results) != len(cases) {
		t.Fatalf("Node response: %v %s", err, output)
	}
	t.Logf("Actual JSON.parse oracle: %s; cases=%d", expected.Node, len(cases))
	for i, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			var parsed any
			err := text16.Unmarshal([]byte(tc.Raw), &parsed)
			want := expected.Results[i]
			if want.OK != (err == nil) {
				t.Fatalf("validation changed for %q: Go=%v Node=%+v", tc.Raw, err, want)
			}
			if err == nil {
				return
			}
			if got := value.JSONError([]byte(tc.Raw), err); got != want.Message {
				t.Fatalf("raw=%q\nGo parser=%v\nGo diagnostic=%q\nNode diagnostic=%q", tc.Raw, err, got, want.Message)
			}
		})
	}
}

func TestJSONErrorPreservesNonSyntaxErrors(t *testing.T) {
	err := errors.New("independent non-syntax failure")
	if got := value.JSONError([]byte(`{}`), err); got != err.Error() {
		t.Fatal(got)
	}
}
