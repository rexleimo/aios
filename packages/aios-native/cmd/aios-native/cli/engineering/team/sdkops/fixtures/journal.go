package fixtures

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// JournalInput names the original finite journal record fixture. The canonical
// journal store owns file layout, projection and legacy field loss.
type JournalInput struct {
	Record              string         `json:"record"`
	Outcome             string         `json:"outcome"`
	SessionID           string         `json:"sessionId"`
	LegacyDirectory     bool           `json:"legacyDirectory"`
	SelfReport          map[string]any `json:"selfReport"`
	SafeBypass          map[string]any `json:"safeBypass"`
	LatestRecordCorrupt bool           `json:"latestRecordCorrupt"`
	LatestNumber        int            `json:"latestNumber"`
}

// JournalResult exposes the actual canonical files and their readback.
type JournalResult struct {
	Iteration      scheduling.Iteration `json:"iteration"`
	Record         map[string]any       `json:"record"`
	Latest         *journal.Latest      `json:"latest,omitempty"`
	LegacyRecord   map[string]any       `json:"legacyRecord,omitempty"`
	Paths          map[string]string    `json:"paths"`
	WrittenName    string               `json:"writtenName"`
	CrossReadEqual bool                 `json:"crossReadEqual"`
}

func journalStore(workspace, session string) (journal.Store, error) {
	owner, err := store.Open(store.Config{Workspace: workspace})
	if err != nil {
		return journal.Store{}, err
	}
	defer owner.Close()
	dir := owner.SessionPaths(session).Dir
	return journal.Store{WorkspaceRoot: workspace, Session: session, SessionDir: dir}, nil
}

// Journal exercises the existing journal file ledger through its canonical
// store; it never re-implements normalization or ordering.
func Journal(raw json.RawMessage, workspace string) (JournalResult, error) {
	var in JournalInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return JournalResult{}, err
	}
	session := in.SessionID
	if session == "" {
		session = "synthetic"
	}
	owner, err := journalStore(workspace, session)
	if err != nil {
		return JournalResult{}, err
	}
	if err := os.MkdirAll(owner.Dir(), 0755); err != nil {
		return JournalResult{}, err
	}
	outcome := in.Outcome
	if outcome == "" {
		outcome = "noop"
	}
	record := map[string]any{"schemaVersion": 1, "sessionId": session, "outcome": outcome, "stage": "development", "summary": "finite journal record"}
	if in.LegacyDirectory {
		legacy := map[string]any{"schemaVersion": 1, "iteration": 1, "sessionId": session, "outcome": outcome, "stage": "development", "summary": "finite journal record", "selfReport": in.SelfReport, "safeBypass": in.SafeBypass}
		rawLegacy, err := p.MarshalJSONValue(legacy)
		if err != nil {
			return JournalResult{}, err
		}
		if err := os.WriteFile(filepath.Join(owner.Dir(), "iteration-0001.json"), rawLegacy, 0644); err != nil {
			return JournalResult{}, err
		}
		latest, err := owner.Latest()
		if err != nil {
			return JournalResult{}, err
		}
		read, err := owner.Read("iteration-0001.json")
		if err != nil {
			return JournalResult{}, err
		}
		return JournalResult{Latest: latest, LegacyRecord: read, Paths: owner.Paths(), WrittenName: "iteration-0001.json"}, nil
	}
	iteration, err := scheduling.Normalize(record, time.UnixMilli(1700000000000))
	if err != nil {
		return JournalResult{}, err
	}
	iteration.SessionID = session
	iteration.Iteration = 1
	if in.LatestRecordCorrupt {
		number := in.LatestNumber
		if number < 2 {
			number = 2
		}
		for n := 1; n <= number; n++ {
			i := iteration
			i.Iteration = n
			if err := owner.Append(i, nil); err != nil {
				return JournalResult{}, err
			}
		}
		corrupt := []byte("{\"iteration\":")
		if err := os.WriteFile(filepath.Join(owner.Dir(), journal.IterationName(number)), corrupt, 0644); err != nil {
			return JournalResult{}, err
		}
		latest, err := owner.Latest()
		if err != nil {
			return JournalResult{}, err
		}
		return JournalResult{Latest: latest, Paths: owner.Paths()}, nil
	}
	if err := owner.Append(iteration, nil); err != nil {
		return JournalResult{}, err
	}
	name := journal.IterationName(1)
	read, err := owner.Read(name)
	if err != nil {
		return JournalResult{}, err
	}
	if read == nil {
		return JournalResult{}, errors.New("canonical journal record absent after write")
	}
	return JournalResult{Iteration: iteration, Record: read, Paths: owner.Paths(), WrittenName: name, CrossReadEqual: reflect.DeepEqual(read, scheduling.Object(iteration))}, nil
}
