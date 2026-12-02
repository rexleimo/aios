package adapters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	teamcli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
)

func TestIndependentOriginalFilePolicyRequestsThroughPublicSDK(t *testing.T) {
	rows := []struct {
		scenarioID string
		request    string
		wantOK     bool
		want       map[string]any
	}{
		{
			scenarioID: "read-only-blocked",
			request:    `{"schemaVersion":1,"op":"file-policy","inputs":{"canEditFiles":false,"ownedPathPrefixes":["src/core/"],"filesTouched":["src/core/a.go"]}}`,
			wantOK:     false,
			want: map[string]any{
				"ok":         false,
				"violations": []any{"src/core/a.go (role is read-only for this phase)"},
			},
		},
		{
			scenarioID: "owned-prefix-allowed",
			request:    `{"schemaVersion":1,"op":"file-policy","inputs":{"canEditFiles":true,"ownedPathPrefixes":["src/core/"],"filesTouched":["src/core/a.go","./src/core/sub/b.go"]}}`,
			wantOK:     true,
			want: map[string]any{
				"ok":         true,
				"violations": []any{},
			},
		},
		{
			scenarioID: "outside-prefix-blocked",
			request:    `{"schemaVersion":1,"op":"file-policy","inputs":{"canEditFiles":true,"ownedPathPrefixes":["src/core/"],"filesTouched":["src/core/a.go","docs/readme.md"]}}`,
			wantOK:     false,
			want: map[string]any{
				"ok":         false,
				"violations": []any{"docs/readme.md (not under ownedPathPrefixes: src/core/)"},
			},
		},
	}
	for _, row := range rows {
		t.Run(row.scenarioID, func(t *testing.T) {
			app := defaultApp(t, t.TempDir())
			var output bytes.Buffer
			if err := teamcli.SDK(context.Background(), bytes.NewReader([]byte(row.request)), &output, app.Team); err != nil {
				t.Fatal(err)
			}
			var actual map[string]any
			if err := json.Unmarshal(output.Bytes(), &actual); err != nil {
				t.Fatal(err)
			}
			if actual["ok"] != row.wantOK {
				t.Fatalf("ok=%v want %v: %s", actual["ok"], row.wantOK, output.Bytes())
			}
			if !reflect.DeepEqual(actual, row.want) {
				t.Fatalf("file-policy output differs:\nactual=%#v\nwant  =%#v", actual, row.want)
			}
		})
	}
}
