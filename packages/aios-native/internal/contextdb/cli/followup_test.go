package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/cli"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	driver "modernc.org/sqlite"
)

// A test-only process adapter lets the immutable public regression exercise
// fresh cli.Run source without rebuilding the parent's held root executable.
func TestMain(m *testing.M) {
	if os.Getenv("AIOS_CONTEXTDB_FOLLOWUP_TEST_PROCESS") == "1" && len(os.Args) > 1 && os.Args[1] == "contextdb" {
		if err := cli.Run(context.Background(), os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func followupStore(t *testing.T) *store.Store {
	t.Helper()
	workspace := t.TempDir()
	s, err := store.Open(store.Config{Workspace: workspace, Env: map[string]string{
		"AIOS_HOME": workspace, "AIOS_NO_WORKSPACE_REGISTRY": "1",
		"AIOS_ICU_LIBRARY_DIR": os.Getenv("AIOS_ICU_LIBRARY_DIR"),
		"CONTEXTDB_SEMANTIC":   "1", "CONTEXTDB_SEMANTIC_PROVIDER": "token",
	}, IndexFactory: func(file string) (contextdb.Index, error) { return sqlite.Open(file) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err = s.CreateSession(context.Background(), contextdb.Record{"sessionId": "followup", "agent": "review", "project": "p", "goal": "needle"}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFollowupDerivedCostPresentationAndWire(t *testing.T) {
	s, ctx := followupStore(t), context.Background()
	cp, err := s.WriteCheckpoint(ctx, contextdb.Record{"sessionId": "followup", "summary": "overflow", "telemetry": contextdb.Record{"cost": contextdb.Record{"inputTokens": 1e308, "outputTokens": 1e308}}})
	if err != nil {
		t.Fatal(err)
	}
	total := value.Object(value.Object(cp["telemetry"])["cost"])["totalTokens"]
	if !value.Numeric(total) || !math.IsInf(value.Number(total), 1) || value.String(total) != "Infinity" {
		t.Fatalf("derived cost lost numeric/presentation value: %v", total)
	}
	encoded, err := text16.Marshal(cp)
	if err != nil || !bytes.Contains(encoded, []byte(`"totalTokens":null`)) {
		t.Fatalf("checkpoint wire: %s %v", encoded, err)
	}
	if _, err = text16.Marshal(math.Inf(1)); err == nil {
		t.Fatal("global nonfinite rejection changed")
	}
	summary, err := os.ReadFile(s.SessionPaths("followup").Summary)
	if err != nil || !bytes.Contains(summary, []byte("totalTokens=Infinity")) {
		t.Fatalf("summary: %s %v", summary, err)
	}
	for _, rebuild := range []bool{false, true} {
		if rebuild {
			if _, err = s.RebuildIndex(ctx); err != nil {
				t.Fatal(err)
			}
		}
		packet, err := packet.Build(ctx, s, contextdb.Record{"sessionId": "followup", "recallStrategy": "tail"})
		if err != nil || strings.Count(packet.Markdown, "totalTokens=Infinity") < 2 {
			t.Fatalf("packet after rebuild=%v: %s %v", rebuild, packet.Markdown, err)
		}
		out, err := query.SearchCheckpoints(ctx, s, contextdb.Record{"sessionId": "followup", "query": "overflow"})
		wire, jsonErr := text16.Marshal(out)
		if err != nil || jsonErr != nil || !bytes.Contains(wire, []byte(`"totalTokens":null`)) {
			t.Fatalf("SQLite after rebuild=%v: %s %v %v", rebuild, wire, err, jsonErr)
		}
	}
	t.Log("public checkpoint, numeric coercion, summary, packet, SQLite and rebuild: internal Infinity / JSON null; global rejection retained")
}

func TestFollowupSearchDerivedInfinityBoundary(t *testing.T) {
	s, ctx := followupStore(t), context.Background()
	if _, err := s.AppendEvent(ctx, contextdb.Record{"sessionId": "followup", "role": "user", "text": "needle event"}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		limit     float64
		all       bool
		wantError bool
	}{{"semantic finite REAL", 1e30, false, true}, {"all finite REAL", 1e30, true, true}, {"semantic derived Infinity", 1e308, false, false}, {"all derived Infinity", 1e308, true, false}} {
		t.Run(test.name, func(t *testing.T) {
			input := contextdb.Record{"query": "needle", "limit": test.limit, "semantic": true}
			search := query.SearchEvents
			if test.all {
				search, input["scope"] = query.SearchMemory, "all"
			}
			out, err := search(ctx, s, input)
			if test.wantError {
				if err == nil || !strings.Contains(err.Error(), "datatype mismatch") {
					t.Fatalf("authentic SQL mismatch missing: %v %v", out, err)
				}
			} else if err != nil || len(out["results"].([]contextdb.Record)) != 1 {
				t.Fatalf("TS nonfinite adapter fallback: %v %v", out, err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(s.Root, "index", "context.db")); err != nil {
		t.Fatal(err)
	}
}

func TestFollowupCLIRealSQLiteErrorMetadataAndRecovery(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("AIOS_HOME", workspace)
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	run := func(args ...string) (string, error) {
		var output bytes.Buffer
		err := cli.Run(context.Background(), append(args, "--workspace", workspace), &output)
		return output.String(), err
	}
	if _, err := run("session:new", "--session-id", "followup", "--agent", "a", "--project", "p", "--goal", "needle"); err != nil {
		t.Fatal(err)
	}
	if _, err := run("event:add", "--session", "followup", "--role", "user", "--text", "needle"); err != nil {
		t.Fatal(err)
	}
	output, err := run("search", "--query", "needle", "--limit", "1e30", "--semantic")
	var original *driver.Error
	if err == nil || output != "" || err.Error() != "datatype mismatch" || !errors.As(err, &original) || original.Code() != 20 {
		t.Fatalf("SQLite CLI presentation/metadata: output=%q err=%v original=%v", output, err, original)
	}
	output, err = run("search", "--query", "needle", "--limit", "1e400")
	if err != nil || !strings.Contains(output, `"eventId": "followup#1"`) {
		t.Fatalf("CLI nonfinite input filtering/recovery: %q %v", output, err)
	}
	t.Log("authentic SQLite error unwraps to modernc Code=20; exact CLI message; ordinary search recovers and 1e400 retains input fallback")
}

func TestFollowupExponentIDLookupBeforeAndAfterRebuild(t *testing.T) {
	s, ctx := followupStore(t), context.Background()
	file := s.SessionPaths("followup").State
	state, err := store.ReadJSON(file)
	if err != nil {
		t.Fatal(err)
	}
	state["lastEventSeq"], state["lastCheckpointSeq"] = "1e21", "1e21"
	data, err := text16.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AppendEvent(ctx, contextdb.Record{"sessionId": "followup", "role": "user", "text": "exponent"}); err != nil {
		t.Fatal(err)
	}
	for _, rebuild := range []bool{false, true} {
		if rebuild {
			if _, err = s.RebuildIndex(ctx); err != nil {
				t.Fatal(err)
			}
		}
		row, err := s.Index.EventByID(ctx, "followup#1e+21")
		if err != nil || row["text"] != "exponent" || value.Number(row["seq"]) != 1e21 {
			t.Fatalf("lookup after rebuild=%v: %v %v", rebuild, row, err)
		}
	}
}
