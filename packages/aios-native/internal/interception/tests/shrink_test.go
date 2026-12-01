package interception_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	i "github.com/rexleimo/aios/packages/aios-native/internal/interception"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestShrinkerPublicOracle(t *testing.T) {
	raws := []j.Value{j.Str(""), j.Str(" \t\r\n\ufeff"), j.Str("ok"), j.Num(123), j.Arr(j.Str("one"), j.Str("two")), j.Obj(),
		j.Str("start\r\nError: failed at src/app.ts:42\r\nexit code 1\nend"),
		j.Str("\u212aerror\u017fFAILED\nterror\npanic!\nfoo_error\nerror中文\nEXCEPTION"),
		j.Str("model router\nmodelId=x\nrole: developer\njobId: 4\nwi.12 handoff\nfromRole toRole\nrequired fields\noutput contract\noutput only"),
		j.Str("src/app.mjs:42\nsrc/a.tsx:17\nsrc/a.go:1\nsrc/a.rs:2\nsrc/a.py:3\nC:\\path\\foo.txt\nstatus: ok"),
		j.Str(strings.Repeat("x", 159)), j.Str(strings.Repeat("x", 160)), j.Str(strings.Repeat("😀", 120)), j.Str(strings.Repeat("😀", 121)),
		j.Str("first\n" + strings.Repeat("a", 180) + "\n" + strings.Repeat("b", 180) + "\nlast"),
		j.Str(strings.Repeat("x", 300) + " error src/a.ts:22"), j.Str(strings.Repeat("x ", 200) + " src/a.ts:22"),
		j.Str("cliCommand=codex exec --json -m gpt-6 " + strings.Repeat("prompt ", 60)),
		j.Str("cliCommand=codex exec --json -m gpt-6\v" + strings.Repeat("prompt ", 60)),
		j.Str("cliCommand=tool -p " + strings.Repeat("prompt ", 60)), j.Str("cliCommand=tool --print " + strings.Repeat("😀", 200)),
		j.Str("cliCommand=tool\u2028-p " + strings.Repeat("p", 250)), j.Str(strings.Repeat("line\n", 16)),
		parse(t, `"\ud800 line\nerror \udfff"`)}
	limits := []j.Value{j.Obj(), parse(t, `{"maxErrorLines":0,"maxKeyLines":0,"maxSummaryLines":0}`), parse(t, `{"maxErrorLines":-1,"maxKeyLines":-2,"maxSummaryLines":-1}`),
		parse(t, `{"maxErrorLines":"2.8","maxKeyLines":"2","maxSummaryLines":"2.9"}`), parse(t, `{"maxErrorLines":"bad","maxKeyLines":"bad","maxSummaryLines":"bad"}`),
		parse(t, `{"maxErrorLines":null,"maxKeyLines":null,"maxSummaryLines":null}`), parse(t, `{"maxErrorLines":1e400,"maxKeyLines":1e400,"maxSummaryLines":-1e400}`)}
	cases := []oracleCase{}
	for _, raw := range raws {
		for _, limit := range limits {
			v := j.Obj(j.Field("raw", raw), j.Field("thresholds", limit), j.Field("exitCode", j.Str("7")))
			cases = append(cases, oracleCase{Operation: "shrink", InputJSON: encode(t, v)})
		}
	}
	for _, input := range []string{`{"raw":"one\ntwo\nthree","thresholds":{"maxSummaryLines":1e400}}`, `{"raw":"one\ntwo\nthree","thresholds":{"maxSummaryLines":-1e400}}`, `{"raw":"error\nfailed\npanic","thresholds":{"maxErrorLines":1e400,"maxKeyLines":1e400}}`} {
		cases = append(cases, oracleCase{Operation: "shrink", InputJSON: input})
	}
	results := oracle(t, cases)
	for n, c := range cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			actual, err := i.Transform(context.Background(), c.Operation, []byte(c.InputJSON), "")
			if err != nil {
				t.Fatal(err)
			}
			if results[n].Error != "" {
				t.Fatal(results[n].Error)
			}
			checkJSON(t, actual, results[n].ValueJSON)
		})
	}
}
