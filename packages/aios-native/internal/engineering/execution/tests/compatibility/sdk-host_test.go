package compatibility_test

import (
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"testing"
)

func TestEXEC_A01_ClosedLanguageTranscript(t *testing.T) {
	for _, body := range []string{
		`{"schemaVersion":1,"op":"exec","params":{},"language":{"values":[]}}`,
		`{"schemaVersion":1,"op":"attachTurnRecall","params":{"path":"untrusted"},"language":{"values":[]}}`,
		`{"schemaVersion":1,"op":"attachTurnRecall","params":{},"language":{"values":[],"request":"arbitrary"}}`,
		`{"schemaVersion":1,"op":"attachTurnRecall","params":{},"language":{"values":[{}]}}`,
		`{"schemaVersion":1,"op":"attachTurnRecall","params":{},"language":{"values":["",true]}}`,
		`{"schemaVersion":1,"op":"classifyOneShotFailure","params":{},"language":{"values":[false,"unused"]}}`,
		`{"schemaVersion":1,"op":"classifyOneShotFailure","params":{},"language":{"values":["not-bool"]}}`,
		`{"schemaVersion":1,"op":"attachTurnRecall","params":{},"language":{"values":["","","","","","","",""]}}`,
	} {
		t.Run(body, func(t *testing.T) {
			if _, e := turn.SDK([]byte(body)); e == nil {
				t.Fatal("invalid host input accepted")
			}
		})
	}
	for _, row := range []struct{ op, request string }{
		{"attachTurnRecall", "recall-string"}, {"classifyOneShotFailure", "detail-truthy"}, {"resolveTaskRouteDecision", "route-prompt"}, {"resolveRoutedSubagentClient", "env-route"},
	} {
		raw, e := turn.SDK([]byte(`{"schemaVersion":1,"op":"` + row.op + `","params":{},"language":{"values":[]}}`))
		if e != nil {
			t.Fatal(e)
		}
		var got struct {
			SchemaVersion int
			Present       bool
			Language      struct{ Request string }
		}
		if e := json.Unmarshal(raw, &got); e != nil {
			t.Fatal(e)
		}
		if got.SchemaVersion != 1 || got.Present || got.Language.Request != row.request {
			t.Fatalf("closed request: %s", raw)
		}
	}
}
