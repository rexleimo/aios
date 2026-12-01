package reporting_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestOriginalHistoryProjectionAndSourceErrorsThroughPublicSDK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "history-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			request, err := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", row.Get("op")), j.Field("inputs", row.Get("inputs"))), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{})
			if expected := row.Get("error"); expected.Kind == j.String {
				if err == nil || err.Error() != expected.Text {
					t.Fatal("original history error changed", err, expected.Text)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, _ := j.Stringify(actual, 0)
			want, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original history projection changed\nnative=%s\nsource=%s", got, want)
			}
		})
	}
}
