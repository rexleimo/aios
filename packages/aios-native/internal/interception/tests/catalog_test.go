package interception_test

import (
	"fmt"
	"strings"
	"testing"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestCatalogPublicOracleAndStoredBytes(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	cases := []string{
		`{"result":{"tools":[]},"metrics":{"enabled":true}}`,
		`{"result":null,"metrics":{"enabled":true}}`,
		`{"result":{"z":1000000000000000128,"2":"two","1":"one","a":1,"z":-0,"tools":[{"name":"fixture","description":"  line\u00a0\u2028two\ufeff \ud800  ","inputSchema":{"properties":{"z":{},"2":{},"1":{},"a":{},"z":{"x":1}},"required":["z",2,null,{"x":1}]},"safetyNotes":["explicit",null,1,{"x":1}],"mutation":"  writes local file  ","unknown":{"a":-0,"2":2,"1":1}}],"html":"<>&","line":"\u2028\u2029"},"sessionId":" ../😀/catalog ","host":"fixture","metrics":{"enabled":true}}`,
		`{"result":{"tools":[null,1,"x",[],{"name":false,"description":{},"input_schema":{"properties":[1,2],"required":"0"},"safety_notes":[true,[],{}],"mutation":false}]},"metrics":{"enabled":true}}`,
		`{"result":{"tools":[{"inputSchema":{"properties":{"x":1},"required":{"bad":true}}}]}}`,
		`{"result":[],"metrics":{"enabled":"true"}}`,
		`{"result":{"tools":[{"name":"delete_without_explicit_safety","description":"dangerous delete write","inputSchema":{}}]},"metrics":{"enabled":true}}`,
		`{"result":{"tools":[{"name":"unicode-includes","inputSchema":{"properties":{"\ud83d":{},"\ude00":{},"😀":{},"z":{}},"required":"😀"}}]},"metrics":{"enabled":true}}`,
	}
	for _, n := range []int{178, 179, 180, 181, 1024, 1025} {
		description := strings.Repeat("a", n-1) + "😀"
		cases = append(cases, encode(t, j.Obj(j.Field("result", j.Obj(j.Field("tools", j.Arr(j.Obj(j.Field("name", j.Str("long")), j.Field("description", j.Str(description)), j.Field("inputSchema", j.Obj())))))), j.Field("metrics", parse(t, `{"enabled":true}`)))))
	}
	cases = append(cases, encode(t, j.Obj(j.Field("result", j.Obj(j.Field("tools", j.Arr(j.Obj(j.Field("description", j.Str(strings.Repeat("a", 178)+"😀tail"))))))))))
	for n, input := range cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) { differential(t, "tools-list", input, true) })
	}
}
