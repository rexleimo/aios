package nativesource_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	source "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source"
	f "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

func TestPublicPlanFailuresAreMutationFree(t *testing.T) {
	oracle := original(t)
	for _, client := range []string{"unsupported-client", "codex", "claude", "grok"} {
		t.Run(client, func(t *testing.T) {
			target := t.TempDir()
			s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.Plan(context.Background(), l.Options{Client: client}, "install"); err == nil {
				t.Fatal("unsupported client or unresolved actual native hook capability became success")
			}
			entries, err := os.ReadDir(target)
			if err != nil || len(entries) != 0 {
				t.Fatal("failed Plan mutated target")
			}
		})
	}
	root, target := fixture(t)
	if err := os.WriteFile(filepath.Join(root, "config/native-sync-manifest.json"), []byte(`{"schemaVersion":2}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := source.New(source.Config{SourceRoot: root, TargetRoot: target})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Plan(context.Background(), l.Options{Client: "hermes"}, "install"); err == nil {
		t.Fatal("malformed manifest accepted")
	}
}
func TestOriginalNodeActualPlanApplicationConflictAndCompensationMatrix(t *testing.T) {
	raw, err := os.ReadFile("testdata/application-matrix.json")
	if err != nil {
		t.Fatal(err)
	}
	var matrix struct {
		Client string
		Cases  []struct {
			Name, Mode                               string
			Before, After                            *string
			OK, Exists, MetadataExists, FailMetadata bool
		}
	}
	if err = json.Unmarshal(raw, &matrix); err != nil {
		t.Fatal(err)
	}
	oracle := original(t)
	for _, scenario := range matrix.Cases {
		t.Run(scenario.Name, func(t *testing.T) {
			target := t.TempDir()
			file := filepath.Join(target, "AGENTS.md")
			if scenario.Before != nil {
				if err := os.WriteFile(file, []byte(*scenario.Before), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := source.New(source.Config{SourceRoot: oracle.Root, TargetRoot: target})
			if err != nil {
				t.Fatal(err)
			}
			plans, err := s.Plan(context.Background(), l.Options{Client: matrix.Client}, scenario.Mode)
			if err != nil {
				t.Fatal(err)
			}
			var files p.Files = f.ProjectionStore{}
			if scenario.FailMetadata {
				files = &failMetadata{}
			}
			application := &p.Service{Files: files}
			err = application.ApplyClientProjections(context.Background(), plans)
			if (err == nil) != scenario.OK {
				t.Fatalf("actual application outcome differs from original Node: %v expectedOK%v", err, scenario.OK)
			}
			after, readErr := os.ReadFile(file)
			if (readErr == nil) != scenario.Exists {
				t.Fatal("original Node and Go target existence differ")
			}
			if scenario.After != nil && string(after) != *scenario.After {
				t.Fatalf("original Node and Go bytes differ\ngot:%q\nwant:%q", after, *scenario.After)
			}
			_, err = os.Stat(plans[0].Request.MetadataPath)
			if (err == nil) != scenario.MetadataExists {
				t.Fatal("original Node and Go metadata effect differs")
			}
		})
	}
}
func TestPublicPlanDryRunAndDoctorDrift(t *testing.T) {
	root, target := fixture(t)
	s, err := source.New(source.Config{SourceRoot: root, TargetRoot: target})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	application := &p.Service{Files: f.ProjectionStore{}}
	plans, err := s.Plan(ctx, l.Options{Client: "hermes", DryRun: true}, "install")
	if err != nil {
		t.Fatal(err)
	}
	if err = application.ApplyClientProjections(ctx, plans); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(target)
	if err != nil || len(entries) != 0 {
		t.Fatal("dry-run wrote target files or metadata")
	}
	if err = s.Inspect(ctx, l.Options{Client: "hermes"}); err != nil {
		t.Fatalf("doctor rejected clean uninstalled workspace: %v", err)
	}
	plans, err = s.Plan(ctx, l.Options{Client: "hermes"}, "install")
	if err != nil {
		t.Fatal(err)
	}
	if err = application.ApplyClientProjections(ctx, plans); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(target, "AGENTS.md")
	if err = os.WriteFile(file, []byte("<!-- AIOS NATIVE BEGIN -->\ndrift\n<!-- AIOS NATIVE END -->\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.Inspect(ctx, l.Options{Client: "hermes"}); err == nil {
		t.Fatal("doctor accepted managed content drift")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.Plan(ctx, l.Options{Client: "hermes"}, "install"); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled Plan ignored context")
	}
}

type failMetadata struct {
	f.ProjectionStore
	failed bool
}

func (s *failMetadata) Write(ctx context.Context, file string, raw []byte) error {
	if filepath.Base(file) == ".aios-native-sync.json" && !s.failed {
		s.failed = true
		return errors.New("injected metadata failure")
	}
	return s.ProjectionStore.Write(ctx, file, raw)
}
func TestExistingApplicationOwnsPlanCompensation(t *testing.T) {
	root, target := fixture(t)
	file := filepath.Join(target, "AGENTS.md")
	before := []byte("# user original\r\n")
	if err := os.WriteFile(file, before, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := source.New(source.Config{SourceRoot: root, TargetRoot: target})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.Plan(context.Background(), l.Options{Client: "hermes"}, "install")
	if err != nil {
		t.Fatal(err)
	}
	application := &p.Service{Files: &failMetadata{}}
	if err = application.ApplyClientProjections(context.Background(), plans); err == nil {
		t.Fatal("injected actual application error became success")
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(before) {
		t.Fatal("existing application did not compensate exact original user bytes")
	}
}
