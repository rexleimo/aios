package startup_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// Existing public types only: this assertion compiles before the new error exists.
type startupProof interface {
	StartupSettlement() (bool, process.Termination)
}

func init() {
	process.Worker()
	if len(os.Args) == 2 && os.Args[1] == "--startup-settlement-sleeper" {
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
}

type ownedInput struct {
	closed atomic.Bool
	err    error
}

func (r *ownedInput) Read([]byte) (int, error) { return 0, io.EOF }
func (r *ownedInput) Close() error             { r.closed.Store(true); return r.err }

func startupSnapshot(t *testing.T, err error) (process.Termination, bool, bool) {
	t.Helper()
	var proof startupProof
	if !errors.As(err, &proof) {
		t.Fatalf("real startup failure lacks public owner settlement: %v", err)
	}
	attempted, term := proof.StartupSettlement()
	// Read additive public JSON without requiring its new Go field to compile
	// against the unchanged baseline. The real error/interface assertion is RED.
	raw, marshalErr := json.Marshal(term)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	var facts struct {
		NoLaunch bool `json:"noLaunch"`
	}
	if err := json.Unmarshal(raw, &facts); err != nil {
		t.Fatal(err)
	}
	return term, attempted, facts.NoLaunch
}

func TestStartupPrelaunchSettlement(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name  string
		ctx   context.Context
		spec  process.Spec
		cause error
	}{
		{"cancelled", ctx, process.Spec{Path: os.Args[0]}, context.Canceled},
		{"invalid-spec", context.Background(), process.Spec{}, nil},
		{"conflicting-input", context.Background(), process.Spec{Path: os.Args[0], Input: []byte("x")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := &ownedInput{}
			run, err := process.StartOwned(tc.ctx, tc.spec, input, io.Discard, io.Discard)
			if run != nil || err == nil || !input.closed.Load() {
				t.Fatalf("startup refusal/input ownership: %v %v", run, err)
			}
			if tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Fatal("original error identity lost", err)
			}
			term, attempted, noLaunch := startupSnapshot(t, err)
			if attempted || !noLaunch || term.State != "never-started" || term.ChildExit != -1 || !term.OwnedTreeGone || !term.InputJoined || !term.ReadersJoined || term.CleanupError != nil || term.JobProof != nil {
				t.Fatalf("vacant pre-launch proof dishonest: %+v attempted=%t noLaunch=%t", term, attempted, noLaunch)
			}
		})
	}
}

func TestStartupCloseFailureCannotAuthorizeCleanup(t *testing.T) {
	sentinel := errors.New("owned input close failed")
	input := &ownedInput{err: sentinel}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run, err := process.StartOwned(ctx, process.Spec{Path: os.Args[0]}, input, io.Discard, io.Discard)
	if run != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, sentinel) {
		t.Fatalf("startup error chain lost actual input close failure: %v", err)
	}
	term, attempted, noLaunch := startupSnapshot(t, err)
	if attempted || !noLaunch || term.State != "unprovable" || term.InputJoined || !errors.Is(term.CleanupError, sentinel) {
		t.Fatalf("failed close authorized cleanup: %+v", term)
	}
}

func TestStartupOSRefusalSettlement(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad-image.exe")
	if err := os.WriteFile(bad, []byte("not an executable image\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		spec process.Spec
	}{
		{"missing", process.Spec{Path: filepath.Join(t.TempDir(), "missing.exe")}},
		{"bad-image", process.Spec{Path: bad}},
		{"invalid-cwd", process.Spec{Path: os.Args[0], Cwd: filepath.Join(t.TempDir(), "missing-directory")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := &ownedInput{}
			run, err := process.StartOwned(context.Background(), tc.spec, input, io.Discard, io.Discard)
			if run != nil || err == nil || !input.closed.Load() {
				t.Fatalf("actual OS refusal missing: %v %v", run, err)
			}
			term, attempted, noLaunch := startupSnapshot(t, err)
			if !attempted {
				t.Fatal("actual startup attempt omitted")
			}
			if runtime.GOOS == "windows" {
				var native syscall.Errno
				if !errors.As(err, &native) || native == 0 {
					t.Fatal("native startup error identity lost through wrapper", err)
				}
				if !noLaunch || term.State != "never-started" || !term.OwnedTreeGone || !term.InputJoined || !term.ReadersJoined || term.CleanupError != nil {
					t.Fatalf("atomic native refusal lacks closed/vacant settlement: %+v", term)
				}
			} else if noLaunch || term.State != "unprovable" || term.OwnedTreeGone {
				t.Fatalf("launched POSIX worker without joined report was misrepresented: %+v noLaunch=%t", term, noLaunch)
			}
			t.Logf("real OS refusal %s attempted=%t noLaunch=%t state=%s", tc.name, attempted, noLaunch, term.State)
		})
	}
}
