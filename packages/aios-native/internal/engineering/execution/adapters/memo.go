package adapters

import (
	"context"

	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/automatic"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Memo struct {
	Workspace string
	CallerCWD string
	Env       map[string]string
}

func (m Memo) data() (*store.Store, error) {
	return store.Open(store.Config{Workspace: m.Workspace, Env: m.Env})
}

func compact(value string) string {
	units := []uint16{}
	space := false
	for _, unit := range text16.Units(value) {
		if text16.IsSpace(rune(unit)) {
			space = len(units) > 0
			continue
		}
		if space {
			units = append(units, ' ')
			space = false
		}
		units = append(units, unit)
	}
	return text16.FromUnits(units)
}

// Record consumes the canonical automatic-memory application. Execution owns
// declaration selection and turn identity; Memo owns content, safety detail,
// candidate governance, deduplication, best-effort receipts and storage effects.
func (m Memo) Record(ctx context.Context, in turn.MemoRequest) error {
	declaration := turn.ParseDeclaration(in.Output)
	if !declaration.Found || declaration.Verified == nil || !*declaration.Verified {
		return nil
	}
	data, err := m.data()
	if err != nil {
		return err
	}
	outcome := "success"
	if in.ExitCode != 0 || in.Options.CheckpointStatus == "blocked" {
		outcome = "failed"
	}
	_, err = automatic.New(data, data).Record(ctx, automatic.Input{
		TextInput: automatic.TextInput{
			Prompt: in.Options.Prompt, Response: in.Output, Outcome: outcome,
			Refs:               contextstore.TouchedFiles(m.Workspace, m.CallerCWD, in.Options.Prompt, in.Output),
			DeclaredConclusion: declaration.Conclusion,
		},
		SessionID: in.Options.Session, Agent: in.Options.Agent,
		TurnID: in.ResponseTurnID, RunID: in.PromptTurnID, Verified: true,
		SourceRef: "contextdb:" + in.Options.Session + "#" + in.ResponseTurnID,
	})
	return err
}
