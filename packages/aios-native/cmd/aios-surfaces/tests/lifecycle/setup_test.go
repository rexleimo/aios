package lifecycle_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	store "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/install-state"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

type workflow struct{ calls *[]string }

func (w workflow) Prepare(context.Context, bool) error {
	*w.calls = append(*w.calls, "workflow")
	return nil
}

type components struct {
	root, fail string
	calls      *[]string
}

func (c components) Install(_ context.Context, name string, _ l.Options) error {
	*c.calls = append(*c.calls, "install:"+name)
	if name == c.fail {
		return errors.New("fixture denied")
	}
	return os.WriteFile(filepath.Join(c.root, name+".installed"), []byte(name), 0600)
}
func (c components) Doctor(_ context.Context, name string, _ l.Options) error {
	*c.calls = append(*c.calls, "doctor:"+name)
	return nil
}
func (c components) Uninstall(_ context.Context, name string, _ l.Options) error {
	*c.calls = append(*c.calls, "uninstall:"+name)
	return nil
}

type tripwire struct{ t *testing.T }

func (w tripwire) Prepare(context.Context, bool) error {
	w.t.Fatal("preview invoked workflow repair")
	return nil
}
func (w tripwire) WriteState(context.Context, string, []string) error {
	w.t.Fatal("preview invoked writer")
	return nil
}
func (w tripwire) Install(context.Context, string, l.Options) error {
	w.t.Fatal("preview invoked installer")
	return nil
}
func (w tripwire) Doctor(context.Context, string, l.Options) error {
	w.t.Fatal("preview invoked probe")
	return nil
}
func (w tripwire) Uninstall(context.Context, string, l.Options) error {
	w.t.Fatal("preview invoked uninstaller")
	return nil
}
func (w tripwire) Initialize(context.Context, l.Options) error {
	w.t.Fatal("preview invoked bootstrap")
	return nil
}
func TestSetupPreview(t *testing.T) {
	t.Run("SETUP-PREVIEW-ABSENT", func(t *testing.T) {
		root := t.TempDir()
		var output bytes.Buffer
		wire := tripwire{t}
		s := l.Service{ProjectRoot: root, Reader: store.State{}, Writer: wire, Components: wire, Workflow: wire, Init: wire, Output: &output}
		_, err := s.Setup(context.Background(), l.Options{DryRun: true, Yes: true, Components: []string{"all"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(identity(t, root)) != 1 {
			t.Fatal("preview wrote tree")
		}
		if strings.Contains(output.String(), "[ok] Installed") {
			t.Fatal(output.String())
		}
	})
	t.Run("INIT-PREVIEW-EXISTING", func(t *testing.T) {
		root := t.TempDir()
		file := put(t, root, "AGENTS.md", "# user\r\n")
		put(t, root, ".claude/settings.local.json", "{\"hooks\":{\"Stop\":[]},\"user\":true}\n")
		before := identity(t, root)
		info, _ := os.Stat(file)
		wire := tripwire{t}
		s := l.Service{ProjectRoot: root, Writer: wire, Components: wire, Workflow: wire, Init: wire}
		_, err := s.Initialize(context.Background(), l.Options{DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		after, _ := os.Stat(file)
		if !reflect.DeepEqual(before, identity(t, root)) || !info.ModTime().Equal(after.ModTime()) {
			t.Fatal("preview changed bytes/mtime")
		}
	})
	t.Run("UNINSTALL-CONFIRM", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "AGENTS.md", "# user\n")
		before := identity(t, root)
		s := l.Service{ProjectRoot: root, Components: tripwire{t}}
		plan, err := s.Uninstall(context.Background(), l.Options{Components: []string{"skills"}, Client: "codex"})
		if err != nil {
			t.Fatal(err)
		}
		if plan.Options.Yes || !reflect.DeepEqual(before, identity(t, root)) {
			t.Fatal("unconfirmed uninstall mutated")
		}
	})
}
func TestSetupRetry(t *testing.T) {
	t.Run("SETUP-RETRY-PARTIAL", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, ".aios/install-state.json", "{\"schemaVersion\":1,\"kind\":\"aios.install-state.v1\",\"completed\":[\"shell\"]}\n")
		progress := store.State{}
		calls := []string{}
		s := l.Service{ProjectRoot: root, Reader: progress, Writer: progress, Components: components{root: root, fail: "skills", calls: &calls}, Workflow: workflow{&calls}}
		_, err := s.Setup(context.Background(), l.Options{Components: []string{"shell", "skills", "native"}, Retry: true})
		if err == nil || err.Error() != "fixture denied" {
			t.Fatalf("wrong failure: %v", err)
		}
		got, _ := progress.ReadState(context.Background(), root)
		if !reflect.DeepEqual(got, []string{"shell"}) {
			t.Fatalf("completion lost %v", got)
		}
		if !reflect.DeepEqual(calls, []string{"workflow", "install:skills"}) {
			t.Fatal(calls)
		}
		absent(t, filepath.Join(root, "native.installed"))
	})
	t.Run("tolerant-state-order-force-and-completion", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, ".aios/install-state.json", "{broken")
		calls := []string{}
		progress := store.State{}
		s := l.Service{ProjectRoot: root, Reader: progress, Writer: progress, Components: components{root: root, calls: &calls}, Workflow: workflow{&calls}}
		_, err := s.Setup(context.Background(), l.Options{Components: []string{"native", "shell"}})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"workflow", "install:shell", "install:privacy", "doctor:shell", "install:native"}
		if !reflect.DeepEqual(calls, want) {
			t.Fatalf("order %v", calls)
		}
		got, _ := progress.ReadState(context.Background(), root)
		if !reflect.DeepEqual(got, []string{"native", "shell"}) {
			t.Fatal(got)
		}
		calls = nil
		_, err = s.Setup(context.Background(), l.Options{Components: []string{"shell", "native"}, Retry: true})
		if err != nil || len(calls) != 0 {
			t.Fatalf("retry %v %v", calls, err)
		}
		_, err = s.Setup(context.Background(), l.Options{Components: []string{"native"}, Force: true})
		if err != nil || !reflect.DeepEqual(calls, []string{"workflow", "install:native"}) {
			t.Fatalf("force %v %v", calls, err)
		}
	})
}
