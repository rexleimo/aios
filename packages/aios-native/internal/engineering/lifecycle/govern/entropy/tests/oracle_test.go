package entropy_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/lifecycle/govern/entropy"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
)

type fixtureFile struct {
	Name, Body string
	Mtime      int64
}
type fixture struct {
	ID, Mode      string
	SessionID     *string
	Retain        int
	Now           int64
	Files         []fixtureFile
	Checkpoints   []json.RawMessage
	CheckpointRaw *string
	BlockArchive  bool
	Report        json.RawMessage
	Manifest      json.RawMessage
	Error         *struct{ Message string }
	FilesAfter    []struct{ Path, SHA256 string }
}

func decode(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func mustWrite(t *testing.T, file string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, body, 0644); err != nil {
		t.Fatal(err)
	}
}
func fixtureTree(t *testing.T, spec fixture) (string, string) {
	t.Helper()
	root := t.TempDir()
	db := filepath.Join(root, ".aios", "context-db")
	session := filepath.Join(db, "sessions", "entropy-session")
	artifacts := filepath.Join(session, "artifacts")
	if err := os.MkdirAll(artifacts, 0755); err != nil {
		t.Fatal(err)
	}
	for _, file := range spec.Files {
		target := filepath.Join(artifacts, file.Name)
		mustWrite(t, target, []byte(file.Body))
		when := time.UnixMilli(file.Mtime)
		if err := os.Chtimes(target, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(artifacts, "dispatch-run-directory.json"), 0755); err != nil {
		t.Fatal(err)
	}
	if spec.BlockArchive {
		mustWrite(t, filepath.Join(session, "archive"), []byte("archive intentionally unavailable"))
	}
	if spec.CheckpointRaw != nil {
		mustWrite(t, filepath.Join(session, "l1-checkpoints.jsonl"), []byte(*spec.CheckpointRaw))
	} else if len(spec.Checkpoints) > 0 {
		raw := []byte{}
		for _, row := range spec.Checkpoints {
			var compact bytes.Buffer
			if err := json.Compact(&compact, row); err != nil {
				t.Fatal(err)
			}
			raw = append(raw, compact.Bytes()...)
			raw = append(raw, '\n')
		}
		mustWrite(t, filepath.Join(session, "l1-checkpoints.jsonl"), raw)
	}
	return root, db
}
func TestImmutableOriginalEntropyOracle(t *testing.T) {
	file := filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "entropy-oracle.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("required immutable oracle fixture:", err)
	}
	var specs []fixture
	if err = json.Unmarshal(raw, &specs); err != nil {
		t.Fatal(err)
	}
	if len(specs) != 11 {
		t.Fatalf("expected all11 oracle fixtures, got %d", len(specs))
	}
	engine, err := icu.New()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	for _, spec := range specs {
		t.Run(spec.ID, func(t *testing.T) {
			root, db := fixtureTree(t, spec)
			session := "entropy-session"
			if spec.SessionID != nil {
				session = *spec.SessionID
			}
			report, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: db, Compare: engine.Compare, Now: func() time.Time { return time.UnixMilli(spec.Now) }}, entropy.Options{SessionID: session, Mode: spec.Mode, Retain: spec.Retain, MinAgeHours: 24})
			if spec.Error != nil {
				if err == nil {
					t.Fatalf("oracle rejected input: %s; Go returned success", spec.Error.Message)
				}
				t.Logf("oracle error=%s; native error=%s", spec.Error.Message, err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var expected any
			if err = json.Unmarshal(spec.Report, &expected); err != nil {
				t.Fatal(err)
			}
			if actual := decode(t, report); !reflect.DeepEqual(actual, expected) {
				t.Fatalf("report differs from immutable oracle\nactual=%#v\nexpected=%#v", actual, expected)
			}
			files := map[string]string{}
			err = filepath.WalkDir(root, func(file string, entry os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() {
					return nil
				}
				relative, _ := filepath.Rel(root, file)
				bytes, err := os.ReadFile(file)
				if err != nil {
					return err
				}
				sum := sha256.Sum256(bytes)
				files[filepath.ToSlash(relative)] = hex.EncodeToString(sum[:])
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != len(spec.FilesAfter) {
				t.Fatalf("filesystem count=%d, oracle=%d", len(files), len(spec.FilesAfter))
			}
			for _, expected := range spec.FilesAfter {
				if expected.Path == report.ManifestPath && report.ManifestPath != "" {
					continue
				}
				if files[expected.Path] != expected.SHA256 {
					t.Fatalf("filesystem body mismatch: %s", expected.Path)
				}
			}
			if report.ManifestPath != "" {
				body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(report.ManifestPath)))
				if err != nil {
					t.Fatal(err)
				}
				var actual, expected any
				if err = json.Unmarshal(body, &actual); err != nil {
					t.Fatal(err)
				}
				if err = json.Unmarshal(spec.Manifest, &expected); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(actual, expected) {
					t.Fatalf("rollback manifest differs: %#v vs %#v", actual, expected)
				}
				// Independently restore actual archived bodies using only the manifest.
				var manifest entropy.Manifest
				if err = json.Unmarshal(body, &manifest); err != nil {
					t.Fatal(err)
				}
				for _, record := range manifest.Archived {
					if err = os.Rename(filepath.Join(root, filepath.FromSlash(record.To)), filepath.Join(root, filepath.FromSlash(record.From))); err != nil {
						t.Fatal(err)
					}
				}
				for _, file := range spec.Files {
					body, err := os.ReadFile(filepath.Join(db, "sessions", "entropy-session", "artifacts", file.Name))
					if err != nil || string(body) != file.Body {
						t.Fatalf("manifest restoration failed: %s: %v", file.Name, err)
					}
				}
			}
		})
	}
}

func TestCancellationAndEvidenceFailuresRemainVisible(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := entropy.Execute(ctx, entropy.Config{}, entropy.Options{SessionID: "session", Mode: "auto"}); err == nil {
		t.Fatal("cancellation swallowed")
	}
	root := t.TempDir()
	report, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: filepath.Join(root, ".aios", "context-db")}, entropy.Options{SessionID: "session", Mode: "dry-run", PersistEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Evidence.Persisted || report.Evidence.Error != "canonical entropy evidence writer unavailable" || report.Evidence.FailureCategory != "entropy-gc-error" {
		t.Fatalf("missing evidence falsely acknowledged: %#v", report.Evidence)
	}
	off, err := entropy.Execute(ctx, entropy.Config{}, entropy.Options{Mode: "off", PersistEvidence: true})
	if err != nil || off.Evidence.Reason != "mode-off" || off.Evidence.Persisted {
		t.Fatalf("off performed work: %#v %v", off, err)
	}
}
