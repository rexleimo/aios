package producers_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers"
	disk "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	progress "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/install-state"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

type workflow struct{}

func (workflow) Prepare(context.Context, bool) error { return nil }

type failingRex struct{ err error }

func (r failingRex) Install(context.Context, l.Options) error { return r.err }
func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestActualSkillFailureDoesNotMarkCompletionOrRunNative(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	install := filepath.Join(root, "install")
	project := filepath.Join(root, "project")
	home := filepath.Join(root, "home")
	write(t, filepath.Join(project, ".aios/install-state.json"), `{"schemaVersion":1,"kind":"aios.install-state.v1","completed":["shell"]}`)
	write(t, filepath.Join(install, "config/skills-sync-manifest.json"), `{"generatedRoots":{"codex":".codex/skills"},"skills":[{"relativeSkillPath":"one","installCatalogName":"one","clients":["codex"],"scopes":["project"]}]}`)
	write(t, filepath.Join(install, "skill-sources/one/SKILL.md"), "---\nname: one\n---\nbody\n")
	failure := errors.New("fixture Rex projection denied")
	components := p.New(p.Config{InstallRoot: install, ProjectRoot: project, Home: home, RexSkills: failingRex{failure}})
	state := progress.State{}
	service := l.Service{ProjectRoot: project, Reader: state, Writer: state, Components: components, Workflow: workflow{}}
	_, err := service.Setup(ctx, l.Options{Components: []string{"shell", "skills", "native"}, Client: "codex", Scope: "project", Retry: true})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	completed, err := state.ReadState(ctx, project)
	if err != nil || !reflect.DeepEqual(completed, []string{"shell"}) {
		t.Fatalf("partial progress lost: %v %v", completed, err)
	}
	if _, err = os.Stat(filepath.Join(project, ".codex/skills/one/.aios-skill-install.json")); err != nil {
		t.Fatal("actual installed skill lost", err)
	}
	if _, err = os.Stat(filepath.Join(project, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("native ran after failed adjacency")
	}
}
func TestPublicOriginalPreviewsNeedNoUnboundOwners(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	write(t, filepath.Join(root, "AGENTS.md"), "# user\r\n")
	store := disk.Store{}
	before, err := store.Inventory(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct {
		command string
		args    []string
	}{{"setup", []string{"--dry-run", "--client", "all", "--yes"}}, {"init", []string{"--all", "--dry-run"}}, {"uninstall", []string{"--components", "skills", "--client", "codex"}}, {"update", []string{"--dry-run", "--self-update"}}} {
		var out bytes.Buffer
		service := l.Service{Components: p.New(p.Config{ProjectRoot: root}), Reader: progress.State{}, Writer: progress.State{}}
		if err = cli.Run(ctx, request.command, request.args, cli.Config{ProjectRoot: root, InstallRoot: root, Output: &out, Lifecycle: &service}); err != nil {
			t.Fatalf("%s: %v", request.command, err)
		}
	}
	after, err := store.Inventory(ctx, root)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("preview mutated: %v", err)
	}
}

type projectionSource struct{ root string }

func (s projectionSource) Plan(context.Context, l.Options, string) ([]projections.ClientProjection, error) {
	return []projections.ClientProjection{{Client: "codex", Request: projections.Request{RootDir: s.root, Client: "codex", Tier: "deep", MetadataPath: filepath.Join(s.root, ".codex/native.json"), Operations: []projections.Operation{{Kind: "markdown-block", TargetPath: "AGENTS.md", Content: v.NewString("new instructions")}, {Kind: "managed-file", TargetPath: "conflict.md", Content: v.NewString("managed")}}}}}, nil
}
func (projectionSource) Inspect(context.Context, l.Options) error { return nil }
func TestNativeProjectionFailureCompensatesActualFiles(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "AGENTS.md"), "# original user\n")
	write(t, filepath.Join(root, "conflict.md"), "# unmanaged\n")
	store := disk.Store{}
	before, err := store.Inventory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	component := p.NativeProjection{Source: projectionSource{root: root}, Application: entry.NewProjection()}
	if err = component.Install(context.Background(), l.Options{}); err == nil {
		t.Fatal("unmanaged conflict reported success")
	}
	after, err := store.Inventory(context.Background(), root)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("projection compensation lost original bytes", err)
	}
}
func TestMissingActualOwnersCannotBecomeSuccess(t *testing.T) {
	c := p.New(p.Config{})
	for _, id := range []string{"browser", "shell", "rex-skills", "native", "agents", "unknown"} {
		if err := c.Install(context.Background(), id, l.Options{}); err == nil {
			t.Fatalf("%s reported false success", id)
		}
	}
}
