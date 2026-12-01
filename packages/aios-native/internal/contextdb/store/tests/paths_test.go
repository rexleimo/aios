package store_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestMain(m *testing.M) {
	if local := os.Getenv("LOCALAPPDATA"); runtime.GOOS == "windows" && local != "" {
		approved := filepath.Join(local, "Temp", "opencode")
		if err := os.MkdirAll(approved, 0755); err != nil {
			panic(err)
		}
		for _, key := range []string{"TMP", "TEMP", "TMPDIR"} {
			if err := os.Setenv(key, approved); err != nil {
				panic(err)
			}
		}
	}
	os.Exit(m.Run())
}

func TestOpenLazyPathsEnvironmentAndRequiredRealIndex(t *testing.T) {
	root := t.TempDir()
	env := map[string]string{"AIOS_PROJECT_STATE_DIR": " custom-state ", "AIOS_NO_WORKSPACE_REGISTRY": "1"}
	calls := 0
	s, err := store.Open(store.Config{
		Workspace:    filepath.Join(root, " spaced "),
		Env:          env,
		IndexFactory: func(path string) (contextdb.Index, error) { calls++; return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || !strings.HasSuffix(s.WorkspaceRoot, " spaced ") {
		t.Fatal(s.WorkspaceRoot, calls)
	}
	if _, err = os.Stat(s.Root); !os.IsNotExist(err) {
		t.Fatal("Open created files", err)
	}
	env["AIOS_PROJECT_STATE_DIR"] = "changed"
	if s.LookupEnv("AIOS_PROJECT_STATE_DIR") != " custom-state " {
		t.Fatal("environment was not copied")
	}
	if _, err = s.Ensure(context.Background()); err == nil {
		t.Fatal("nil index counted as ensured")
	}
	if _, err = s.SyncIndex(context.Background(), true); err == nil {
		t.Fatal("nil index counted as synced")
	}
	if _, err = s.RebuildIndex(context.Background()); err == nil {
		t.Fatal("nil index counted as rebuilt")
	}

	// Default state root resolves to <workspace>/.aios/context-db.
	defaultStore, err := store.Open(store.Config{Workspace: root, Env: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	wantDefaultState := filepath.Join(root, ".aios")
	wantDefaultRoot := filepath.Join(wantDefaultState, "context-db")
	if defaultStore.StateRoot != wantDefaultState || defaultStore.Root != wantDefaultRoot {
		t.Fatalf("default paths: state=%q root=%q, want %q / %q", defaultStore.StateRoot, defaultStore.Root, wantDefaultState, wantDefaultRoot)
	}

	// Legacy memory/context-db is used when it exists and the preferred root does not.
	legacy := filepath.Join(root, "memory", "context-db")
	if err = os.MkdirAll(legacy, 0755); err != nil {
		t.Fatal(err)
	}
	opened, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": "custom"}})
	if err != nil || opened.Root != legacy {
		t.Fatal(opened, err)
	}

	// Preferred <state>/context-db takes precedence over legacy once created.
	preferred := filepath.Join(root, "custom", "context-db")
	if err = os.MkdirAll(preferred, 0755); err != nil {
		t.Fatal(err)
	}
	opened, err = store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": "custom"}})
	if err != nil || opened.Root != preferred {
		t.Fatal(opened, err)
	}

	// Relative AIOS_PROJECT_STATE_DIR trims outer whitespace and preserves interior spaces.
	fresh := t.TempDir()
	for _, workspace := range []string{fresh, filepath.Join(fresh, " spaced ")} {
		relEnv := map[string]string{"AIOS_PROJECT_STATE_DIR": "./ declared "}
		opened, err := store.Open(store.Config{Workspace: workspace, Env: relEnv})
		if err != nil {
			t.Fatal(err)
		}
		wantState := filepath.Join(workspace, " declared")
		wantRoot := filepath.Join(wantState, "context-db")
		if opened.StateRoot != wantState || opened.Root != wantRoot {
			t.Fatalf("relative state paths for %q: got (%q, %q), want (%q, %q)", workspace, opened.StateRoot, opened.Root, wantState, wantRoot)
		}
	}

	// Home-relative (~) and absolute AIOS_PROJECT_STATE_DIR paths resolve deterministically.
	fakeHome := filepath.Join(fresh, "fake-home")
	tildeStore, err := store.Open(store.Config{
		Workspace: fresh,
		Env:       map[string]string{"AIOS_PROJECT_STATE_DIR": "~/aios-state", "HOME": fakeHome, "USERPROFILE": fakeHome},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(fakeHome, "aios-state"); tildeStore.StateRoot != want {
		t.Fatalf("tilde state root = %q, want %q", tildeStore.StateRoot, want)
	}
	absDir := filepath.Join(fresh, "abs-state")
	absStore, err := store.Open(store.Config{
		Workspace: fresh,
		Env:       map[string]string{"AIOS_PROJECT_STATE_DIR": absDir},
	})
	if err != nil {
		t.Fatal(err)
	}
	if absStore.StateRoot != absDir || absStore.Root != filepath.Join(absDir, "context-db") {
		t.Fatalf("abs state root = (%q, %q)", absStore.StateRoot, absStore.Root)
	}

	// WorkspacePath prefers <state>/workspace when present, otherwise falls back to legacy memory/workspace.
	legacyWS := filepath.Join(fresh, "memory", "workspace")
	if err := os.MkdirAll(legacyWS, 0755); err != nil {
		t.Fatal(err)
	}
	if got := absStore.WorkspacePath(); got != legacyWS {
		t.Fatalf("WorkspacePath legacy = %q, want %q", got, legacyWS)
	}
	preferredWS := filepath.Join(absDir, "workspace")
	if err := os.MkdirAll(preferredWS, 0755); err != nil {
		t.Fatal(err)
	}
	if got := absStore.WorkspacePath(); got != preferredWS {
		t.Fatalf("WorkspacePath preferred = %q, want %q", got, preferredWS)
	}
}

func TestLatestFilesystemFallbackAndMalformedMetaTolerance(t *testing.T) {
	f := newFixture(t)
	f.create(t, "first")
	f.advance(time.Second)
	f.create(t, "second")
	write(t, filepath.Join(f.s.Root, "sessions", "bad", "meta.json"), "{broken")

	rows, err := f.s.ListSessions(context.Background())
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	if rows[0]["sessionId"] != "second" || rows[1]["sessionId"] != "first" {
		t.Fatalf("unexpected ListSessions order: %#v", rows)
	}

	// Healthy SQLite index returns latest session directly.
	latest, err := f.s.FindLatestSession(context.Background(), "codex", "p")
	if err != nil || latest == nil || latest["sessionId"] != "second" {
		t.Fatal(latest, err)
	}

	// When SQLite LatestSession fails, filesystem scan falls back cleanly.
	f.s.Index = &latestFailure{Index: f.s.Index}
	latest, err = f.s.FindLatestSession(context.Background(), "codex", "p")
	if err != nil || latest == nil || latest["sessionId"] != "second" {
		t.Fatal(latest, err)
	}
	missing, err := f.s.FindLatestSession(context.Background(), "different", "p")
	if err != nil || missing != nil {
		t.Fatal(missing, err)
	}
}

type latestFailure struct{ contextdb.Index }

func (i *latestFailure) LatestSession(context.Context, string, string) (contextdb.Record, error) {
	return nil, os.ErrPermission
}

func TestStoreSourceBudgets(t *testing.T) {
	storeDir, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	const maxEntries = 8
	const maxLines = 400
	err = filepath.WalkDir(storeDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			entries, err := os.ReadDir(path)
			if err != nil {
				return err
			}
			if len(entries) > maxEntries {
				t.Errorf("directory %s has %d entries (budget %d)", path, len(entries), maxEntries)
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		content := read(t, path)
		lines := strings.Count(content, "\n")
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			lines++
		}
		if lines > maxLines {
			t.Errorf("file %s has %d lines (budget %d)", path, lines, maxLines)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
