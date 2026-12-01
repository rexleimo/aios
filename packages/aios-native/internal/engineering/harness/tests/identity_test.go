package harness_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/tests/identity"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIndependentOwnedCreationObservations(t *testing.T) {
	file := filepath.Join(t.TempDir(), "identities.json")
	spec := fixtureSpec(t, "identity-grandchild")
	spec.Env = append(spec.Env, "TEAM_ID_FILE="+file)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	run, err := process.StartOwned(ctx, spec, nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()
	var ids map[string]int
	until := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(until) {
		raw, err := os.ReadFile(file)
		if err == nil && json.Unmarshal(raw, &ids) == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(ids) != 2 {
		t.Fatal("missing raw identities")
	}
	observations := map[string]identity.Observation{}
	for role, pid := range ids {
		observed, err := identity.Probe(pid)
		if err != nil || !observed.Exists || observed.Creation == "" {
			t.Fatalf("unknown %s creation identity: %+v %v", role, observed, err)
		}
		observations[role] = observed
	}
	proof, _ := run.Wait()
	clean(t, proof)
	for role, pid := range ids {
		after, err := identity.Probe(pid)
		if err != nil {
			t.Fatal(err)
		}
		if after.Exists && after.Creation == observations[role].Creation {
			t.Fatalf("owned identity still exists: %s pid=%d before=%+v after=%+v", role, pid, observations[role], after)
		}
		t.Logf("role=%s pid=%d creation=%s after=%+v readersJoined=%v inputJoined=%v", role, pid, observations[role].Creation, after, proof.ReadersJoined, proof.InputJoined)
	}
}
