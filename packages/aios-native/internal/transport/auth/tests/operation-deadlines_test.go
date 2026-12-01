package auth_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

// Timers model scheduled remote responses; assertions synchronize on actual
// readiness/ctx cancellation and ordered commands, never on sleeps.
func gapScheduled(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type gapSlowRunner struct {
	base      credentials.CommandRunner
	mu        sync.Mutex
	calls     int
	deadlines []time.Duration
}

func (r *gapSlowRunner) Run(ctx context.Context, args []string) (credentials.Result, error) {
	r.mu.Lock()
	r.calls++
	deadline, ok := ctx.Deadline()
	if ok {
		r.deadlines = append(r.deadlines, time.Until(deadline))
	}
	r.mu.Unlock()
	if err := gapScheduled(ctx, 4*time.Second); err != nil {
		return credentials.Result{}, err
	}
	return r.base.Run(ctx, args)
}
func gapSlowStore(t *testing.T) (credentials.Store, *gapSlowRunner) {
	file := filepath.Join(t.TempDir(), "state.json")
	writeState(t, file, fixtureData{Entries: map[string]string{entry("jimeng", "default", "password"): "private-gap-password", entry("jimeng", "default", "username"): "u"}})
	exe, _ := os.Executable()
	runner := &gapSlowRunner{base: credentials.CommandRunner{Executable: exe, Prefix: []string{"--auth-fixture", "security", file}}}
	return credentials.NewKeychain(runner), runner
}

func TestGapCheckOverallDeadline(t *testing.T) {
	t.Parallel()
	gapOverall(t, "browser_check_auth", 15*time.Second)
}
func TestGapLoginOverallDeadline(t *testing.T) {
	t.Parallel()
	gapOverall(t, "browser_login", 30*time.Second)
}
func gapOverall(t *testing.T, name string, budget time.Duration) {
	f := gapBrowser(t)
	store, runner := gapSlowStore(t)
	ready := make(chan string, 32)
	var mu sync.Mutex
	steps := []string{}
	f.gapHook = func(method string) {
		if method == "Target.detachFromTarget" || method == "Target.closeTarget" {
			return
		}
		mu.Lock()
		steps = append(steps, method)
		mu.Unlock()
		ready <- method
		_ = gapScheduled(f.ctx, 4*time.Second)
	}
	service, _ := auth.NewService(auth.Config{Credentials: store, CDP: cdp.Config{URL: f.url}, Env: func(string) string { return "" }})
	start := time.Now()
	done := make(chan struct{})
	var text string
	var state map[string]any
	go func() { state, text = callTool(t, service, name, `{"site":"jimeng"}`); close(done) }()
	select {
	case <-ready:
	case <-time.After(14 * time.Second):
		t.Fatal("multiple bounded credential commands never reached CDP")
	}
	select {
	case <-done:
	case <-time.After(budget + 5*time.Second):
		t.Fatal("whole operation failed to settle")
	}
	elapsed := time.Since(start)
	require(t, elapsed >= budget-500*time.Millisecond && elapsed < budget+3*time.Second, "overall deadline not dominant/bounded")
	runner.mu.Lock()
	calls := runner.calls
	deadlines := append([]time.Duration{}, runner.deadlines...)
	runner.mu.Unlock()
	require(t, calls >= 2, "not a multiple-command overall deadline scenario")
	for _, d := range deadlines {
		require(t, d > 0 && d <= 5*time.Second, "OS command limit not inherited")
	}
	if name == "browser_check_auth" {
		require(t, state["auth_state_class"] == "unknown", "whole check timeout authenticated")
	} else {
		require(t, text == `{"status": "error", "message": "Authentication request timed out."}`, "whole login timeout unsafe result")
	}
	// The interrupted websocket may still be finishing its scheduled response.
	// Reconnection cleanup is observed via public fixture state after completion.
	assertClean(t, f)
	mu.Lock()
	require(t, len(steps) >= 2, "overall test did not span CDP commands")
	mu.Unlock()
	t.Logf("overall=%s elapsed_ms=%d bounded_os_commands=%d", name, elapsed.Milliseconds(), calls)
}

// CLI's normal list has four adapter calls (<20s at 5s per command). This
// injected Store deliberately performs additional real, bounded adapter reads
// before returning each public Store result, to exercise RunCLI's 30s parent.
type gapAggregateStore struct {
	credentials.Store
	calls int
}

func (s *gapAggregateStore) Exists(ctx context.Context, key credentials.Key) (bool, error) {
	for range 2 {
		s.calls++
		if _, err := s.Store.Exists(ctx, key); err != nil {
			return false, err
		}
	}
	return true, nil
}
func (s *gapAggregateStore) Read(ctx context.Context, key credentials.Key) (credentials.Value, error) {
	for range 2 {
		s.calls++
		if _, err := s.Store.Read(ctx, key); err != nil {
			return credentials.Value{}, err
		}
	}
	return credentials.Value{Text: "public-user", Present: true}, nil
}
func TestGapCLIOverallDeadline(t *testing.T) {
	t.Parallel()
	store, runner := gapSlowStore(t)
	aggregate := &gapAggregateStore{Store: store}
	var out, errout bytes.Buffer
	start := time.Now()
	err := auth.RunCLI(context.Background(), []string{"list"}, auth.Config{Credentials: aggregate}, &out, &errout)
	elapsed := time.Since(start)
	require(t, err != nil && out.Len() == 0 && errout.String() == "error: Credential operation failed.\n", "whole CLI timeout leaked partial output / false success")
	require(t, elapsed >= 29500*time.Millisecond && elapsed < 33*time.Second && aggregate.calls >= 8, "CLI30s did not dominate multiple commands")
	require(t, runner.calls >= 8, "real utility commands did not execute")
	t.Logf("overall=cli elapsed_ms=%d utility_commands=%d", elapsed.Milliseconds(), runner.calls)
}

func TestGapCleanupBudgetExhaustion(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"browser_check_auth", "browser_login"} {
		t.Run(name, func(t *testing.T) {
			f := gapBrowser(t)
			ready := make(chan struct{}, 1)
			f.gapHook = func(method string) {
				if method == "Target.detachFromTarget" {
					ready <- struct{}{}
					<-f.ctx.Done()
				}
			}
			file := filepath.Join(t.TempDir(), "state.json")
			writeState(t, file, fixtureData{Entries: map[string]string{entry("jimeng", "default", "username"): "u", entry("jimeng", "default", "password"): "private-gap-password"}})
			service, _ := auth.NewService(auth.Config{Credentials: fixtureStore(file), CDP: cdp.Config{URL: f.url}, Env: func(string) string { return "" }})
			done := make(chan struct{})
			var inner map[string]any
			var text string
			go func() { inner, text = callTool(t, service, name, `{"site":"jimeng"}`); close(done) }()
			select {
			case <-ready:
			case <-time.After(9 * time.Second):
				t.Fatal("cleanup never ready")
			}
			start := time.Now()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("cleanup exceeded shared2s budget")
			}
			elapsed := time.Since(start)
			require(t, elapsed >= 1800*time.Millisecond && elapsed < 3*time.Second, "exhausted cleanup unbounded")
			if name == "browser_check_auth" {
				require(t, inner["auth_state_class"] == "unknown", "exhausted check cleanup authenticated")
			} else {
				require(t, text == `{"status": "error", "message": "Authentication cleanup failed."}`, "exhausted login cleanup authenticated / unsafe")
			}
			f.mu.Lock()
			require(t, f.targets["external"] && !f.bad, "cleanup touched external target")
			f.mu.Unlock()
			t.Logf("tool=%s cleanup_exhaustion_ms=%d truthful_best_effort=true external_preserved=true", name, elapsed.Milliseconds())
		})
	}
}
