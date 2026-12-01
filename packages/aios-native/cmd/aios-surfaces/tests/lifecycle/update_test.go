package lifecycle_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	disk "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

type releases struct{ calls int }

func (r *releases) List(context.Context, string) ([]d.Release, error) {
	r.calls++
	return []d.Release{{Tag: "v6.9.0"}, {Tag: "v5.0.0"}, {Tag: "v8.0.0", Prerelease: true}, {Tag: "v9.0.0", Draft: true}}, nil
}

type owner struct {
	base, stage string
	cleaned     bool
}

func (o *owner) Create(context.Context) (string, error) {
	var err error
	o.stage, err = os.MkdirTemp(o.base, "stage-")
	return o.stage, err
}
func (o *owner) Cleanup(_ context.Context, file string) error {
	if file != o.stage {
		return errors.New("foreign stage cleanup")
	}
	o.cleaned = true
	return os.RemoveAll(file)
}

type cancelTransport struct {
	cancel   context.CancelFunc
	returned bool
}

func (t *cancelTransport) Stage(ctx context.Context, _ d.Release, root string) error {
	if err := os.WriteFile(filepath.Join(root, "partial"), []byte("archive-partial"), 0600); err != nil {
		return err
	}
	t.cancel()
	<-ctx.Done()
	t.returned = true
	return ctx.Err()
}

type runner struct {
	runtime   d.Runtime
	args, env []string
	cwd       string
}

func (r *runner) Run(_ context.Context, runtime d.Runtime, args []string, cwd string, env []string) error {
	r.runtime = runtime
	r.args = args
	r.cwd = cwd
	r.env = env
	return nil
}
func TestUpdate(t *testing.T) {
	t.Run("UPDATE-READONLY-RELEASE", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "VERSION", "7.0.0\n")
		before := identity(t, root)
		source := &releases{}
		plan, err := d.CheckUpdate(context.Background(), source, "fixture/repo", "7.0.0")
		if err != nil {
			t.Fatal(err)
		}
		if plan.Available || plan.Release.Version != "6.9.0" || source.calls != 1 {
			t.Fatalf("release relation %+v calls=%d", plan, source.calls)
		}
		if !reflect.DeepEqual(before, identity(t, root)) {
			t.Fatal("read-only staged/wrote")
		}
	})
	t.Run("UPDATE-DIRTY-AND-REEXEC", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "VERSION", "7.0.0\n")
		before := identity(t, root)
		plan, err := d.PlanSelfUpdate("7.0.0", true, false)
		if err == nil || plan.Reason != "git-worktree-has-local-changes" || !reflect.DeepEqual(before, identity(t, root)) {
			t.Fatalf("dirty source %+v %v", plan, err)
		}
	})
	t.Run("INSTALL-TRANSPORT-CANCEL", func(t *testing.T) {
		base := t.TempDir()
		old := filepath.Join(base, "old")
		foreign := filepath.Join(base, "foreign")
		put(t, old, "VERSION", "1.0.0\n")
		put(t, foreign, "keep", "foreign")
		oldBefore, foreignBefore := identity(t, old), identity(t, foreign)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		transport := &cancelTransport{cancel: cancel}
		stageOwner := &owner{base: base}
		_, err := d.Stage(ctx, stageOwner, transport, disk.NativeRuntime{}, d.Release{Tag: "v2.0.0"})
		if !errors.Is(err, context.Canceled) || !transport.returned || !stageOwner.cleaned {
			t.Fatalf("cancellation resources %v %+v", err, stageOwner)
		}
		absent(t, stageOwner.stage)
		if !reflect.DeepEqual(oldBefore, identity(t, old)) || !reflect.DeepEqual(foreignBefore, identity(t, foreign)) {
			t.Fatal("cancellation changed other trees")
		}
	})
	t.Run("fresh-authenticated-runtime-and-root-relocation", func(t *testing.T) {
		base := t.TempDir()
		install := filepath.Join(base, "install space")
		artifact := runtimeFixture(t, install)
		r := &runner{}
		err := d.Reexec(context.Background(), artifact, r, install, base, []string{"--client", "codex", "--dry-run"}, []string{"AIOS_ROOT=/fixture/old", "AIOS_ROOT_DIR=/fixture/old", "KEEP=retained"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(r.runtime.Executable, install) || !reflect.DeepEqual(r.args, []string{"cli", "update", "--skip-self-update", "--client", "codex", "--dry-run"}) || !reflect.DeepEqual(r.env, []string{"KEEP=retained"}) {
			t.Fatalf("stale runtime/argv %+v", r)
		}
		put(t, install, "dist/native/win32-x64/aios-native.exe", "tampered")
		if _, err = artifact.Authenticate(context.Background(), install); err == nil {
			t.Fatal("tampered runtime accepted")
		}
	})
}
