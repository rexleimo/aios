package views_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestHUDCanonicalReadMatchesOriginalStateThroughPublicSDK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "hud-state-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var registry providerFixture
	if err = text16.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			root := t.TempDir()
			copyTree(t, row.Get("nativeRoot").Text, root)
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
			defer data.Close()
			at, err := time.Parse(time.RFC3339Nano, row.Get("now").Text)
			if err != nil {
				t.Fatal(err)
			}
			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
			request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("team-hud-state")), j.Field("inputs", row.Get("options"))), 0)
			var output bytes.Buffer
			if err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			native, _ := j.Stringify(actual, 0)
			source, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(native, source) {
				t.Fatalf("original HUD state changed\nnative=%s\nsource=%s", native, source)
			}
			if row.Get("legacyJournalMigrated").Bool {
				if _, err = os.Stat(filepath.Join(root, ".aios/context-db/sessions/s-09/artifacts/worker-journal")); err != nil {
					t.Fatal("canonical journal read migration omitted", err)
				}
			}
		})
	}
}
