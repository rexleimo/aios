package guests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	guest "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type ProviderError struct {
	Message string
	Cause   error
}

func (e *ProviderError) Error() string { return e.Message }
func (e *ProviderError) Unwrap() error { return e.Cause }

type ProviderRequest struct {
	Entry     BoundFile
	Method    string
	Params    json.RawMessage
	TimeoutMS *int
}
type ProviderResult struct {
	Value     json.RawMessage
	Lifecycle guest.Lifecycle
}
type Provider struct {
	Executable BoundFile
	Cwd        string
	Env        []string
}

type firstResponse struct {
	mu      sync.Mutex
	text    string
	settled bool
	ready   chan json.RawMessage
}

func (w *firstResponse) Write(bytes []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.settled {
		// The legacy source tests first nonblank chunk immediately, including
		// partial JSON; waiting for a newline would silently change behavior.
		w.text += text16.DecodeUTF8(bytes)
		for _, line := range strings.Split(w.text, "\n") {
			if strings.TrimSpace(line) != "" {
				w.settled = true
				w.ready <- json.RawMessage(line)
				break
			}
		}
	}
	return len(bytes), nil
}

type stderrCapture struct {
	mu   sync.Mutex
	text string
}

func (w *stderrCapture) Write(bytes []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.text += text16.DecodeUTF8(bytes)
	return len(bytes), nil
}
func (w *stderrCapture) clipped() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	units := text16.Units(w.text)
	if len(units) > 300 {
		units = units[:300]
	}
	return text16.FromUnits(units)
}

func (p Provider) Call(ctx context.Context, request ProviderRequest) (ProviderResult, error) {
	result := ProviderResult{}
	for _, file := range []BoundFile{p.Executable, request.Entry} {
		actual, err := Bind(file.Path)
		if err != nil || file.SHA256 == "" || actual.SHA256 != file.SHA256 {
			return result, &ProviderError{Message: "provider host failed to start", Cause: err}
		}
	}
	if p.Env == nil {
		return result, &ProviderError{Message: "provider host failed to start", Cause: fmt.Errorf("captured environment required")}
	}
	params := request.Params
	if len(params) == 0 {
		params = json.RawMessage(`{}`)
	}
	input, err := json.Marshal(struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}{request.Method, params})
	if err != nil {
		return result, err
	}
	env := append([]string{}, p.Env...)
	for index := len(env) - 1; index >= 0; index-- {
		if strings.EqualFold(strings.SplitN(env[index], "=", 2)[0], "AIOS_PLUGIN_RPC") {
			env = append(env[:index], env[index+1:]...)
		}
	}
	env = append(env, "AIOS_PLUGIN_RPC=1")
	stdout := &firstResponse{ready: make(chan json.RawMessage, 1)}
	stderr := &stderrCapture{}
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	run, err := process.StartOwned(childCtx, process.Spec{Path: p.Executable.Path, Args: []string{request.Entry.Path}, Cwd: p.Cwd, Env: env}, io.NopCloser(strings.NewReader(string(input)+"\n")), stdout, stderr)
	if err != nil {
		return result, &ProviderError{Message: "provider host failed to start", Cause: err}
	}
	timeout := 11000
	if request.TimeoutMS != nil {
		timeout = *request.TimeoutMS
	}
	timer := time.NewTimer(time.Duration(timeout) * time.Millisecond)
	defer timer.Stop()
	type settlement struct {
		termination process.Termination
		err         error
	}
	done := make(chan settlement, 1)
	go func() { t, e := run.Wait(); done <- settlement{t, e} }()
	var settled settlement
	var selected json.RawMessage
	var failure error
	select {
	case selected = <-stdout.ready:
		cancel()
		settled = <-done
	case settled = <-done:
		select {
		case selected = <-stdout.ready:
		default:
			failure = &ProviderError{Message: fmt.Sprintf("provider host exited (code %d) before responding: %s", settled.termination.ChildExit, stderr.clipped())}
		}
	case <-timer.C:
		failure = &ProviderError{Message: fmt.Sprintf("provider host timed out after %dms", timeout)}
		cancel()
		settled = <-done
	case <-ctx.Done():
		failure = ctx.Err()
		cancel()
		settled = <-done
	}
	t := settled.termination
	result.Lifecycle = guest.Lifecycle{State: t.State, ReadersJoined: t.ReadersJoined, InputJoined: t.InputJoined, OwnedTreeGone: t.OwnedTreeGone}
	result.Lifecycle.Proof, _ = json.Marshal(t)
	if !t.ReadersJoined || !t.InputJoined || !t.OwnedTreeGone || t.CleanupError != nil {
		return result, errors.Join(failure, fmt.Errorf("provider host cleanup unproven: %w", settled.err))
	}
	if failure != nil {
		return result, failure
	}
	if !json.Valid(selected) {
		return result, &ProviderError{Message: "provider host returned invalid JSON"}
	}
	result.Value = selected
	return result, nil
}
func AccountRef(pluginID, accountID string) string {
	hash := sha256.Sum256([]byte(pluginID + "\x00" + accountID))
	return hex.EncodeToString(hash[:])[:32]
}
