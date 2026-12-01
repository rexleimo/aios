package maintenance_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
)

func validBuiltAt(t *testing.T, stamp string) {
	t.Helper()
	parsed, err := time.Parse("2006-01-02T15:04:05.000Z", stamp)
	if err != nil || parsed.Format("2006-01-02T15:04:05.000Z") != stamp || time.Since(parsed) > time.Minute || time.Until(parsed) > time.Minute {
		t.Fatalf("invalid generated timestamp %q", stamp)
	}
}

type maintenanceFixture struct {
	t         *testing.T
	workspace string
	s         *store.Store
}

func serviceFixture(t *testing.T) *maintenanceFixture {
	t.Helper()
	base := t.TempDir()
	workspace := filepath.Join(base, "native")
	if err := os.MkdirAll(workspace, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	t.Setenv("AIOS_HOME", filepath.Join(base, "home"))
	s, err := store.Open(store.Config{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	return &maintenanceFixture{t: t, workspace: workspace, s: s}
}

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func (p *maintenanceFixture) put(relative, text string) {
	put(p.t, filepath.Join(p.workspace, filepath.FromSlash(relative)), text)
}

func (p *maintenanceFixture) seed(storage string) {
	p.put(".aios/memo/config.json", `{"active":"`+storage+`"}`)
	row := `{"eventId":"stored:one","text":"fact","space":"default","seq":7,"ts":"2026-01-01T00:00:00Z","role":"assistant","claimStatus":"candidate","provenance":{"trust":"runtime_attested","producerType":"agent","runId":"keep"},"turn":{"opaque":true},"legacy":{"opaque":true}}`
	if storage == "file" {
		p.put(".aios/memo/file/events.jsonl", row+"\n")
	} else {
		p.put(".aios/memo/split/events/default/7.json", row)
	}
	p.put(".aios/memo/"+storage+"/pinned/default.md", " \t\n")
}

func (p *maintenanceFixture) rebuild(storage string) m.Manifest {
	p.t.Helper()
	manifest, err := m.Rebuild(context.Background(), p.s, storage)
	if err != nil {
		p.t.Fatalf("rebuild setup failed: %v", err)
	}
	return manifest
}

func checkByID(checks []m.Check, id string) (m.Check, bool) {
	for _, c := range checks {
		if c.ID == id {
			return c, true
		}
	}
	return m.Check{}, false
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(f string, d os.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !d.IsDir() {
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			r, _ := filepath.Rel(dir, f)
			out[filepath.ToSlash(r)] = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
