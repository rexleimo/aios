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

func TestOriginalHUDRenderAllPresetsAndWatchMetadataThroughPublicSDK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "hud-render-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("team-hud-render")), j.Field("inputs", row.Get("inputs"))), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{}); err != nil {
				t.Fatal(err)
			}
			result, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if result.Kind != j.String || result.Text != row.Get("expected").Text {
				t.Fatalf("original HUD renderer bytes changed\nnative=%q\nsource=%q", result.Text, row.Get("expected").Text)
			}
		})
	}
}
