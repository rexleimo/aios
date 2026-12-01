package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type source struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type specification struct {
	Path      string            `json:"path"`
	Args      []string          `json:"args"`
	Cwd       string            `json:"cwd"`
	Env       map[string]string `json:"env,omitempty"`
	TimeoutMS int               `json:"timeoutMs"`
	OpenInput bool              `json:"openInput,omitempty"`
	Sources   []source          `json:"sources,omitempty"`
}

type outputFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type result struct {
	ID           string              `json:"id"`
	Done         bool                `json:"done"`
	Verification string              `json:"verification"`
	Termination  process.Termination `json:"termination"`
	WaitError    string              `json:"waitError,omitempty"`
	CloseError   string              `json:"closeError,omitempty"`
	SourceDrift  []source            `json:"sourceDrift"`
	Stdout       outputFile          `json:"stdout"`
	Stderr       outputFile          `json:"stderr"`
	ResultPath   string              `json:"resultPath"`
	StartedAt    time.Time           `json:"startedAt"`
	CompletedAt  time.Time           `json:"completedAt"`
}

type run struct {
	id           string
	done         chan struct{}
	cancel       context.CancelFunc
	input        *io.PipeWriter
	result       result
	persistError error
}

func fingerprint(file string) (string, error) {
	bytes, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:]), nil
}

func sourceDrift(sources []source) []source {
	drift := []source{}
	for _, expected := range sources {
		actual, err := fingerprint(expected.Path)
		if err != nil || actual != expected.SHA256 {
			drift = append(drift, source{Path: expected.Path, SHA256: actual})
		}
	}
	return drift
}

func startRun(directory string, spec specification) (*run, error) {
	if !filepath.IsAbs(spec.Path) || !filepath.IsAbs(spec.Cwd) || spec.TimeoutMS < 1 || spec.TimeoutMS > 3600000 {
		return nil, errors.New("absolute executable/cwd and timeoutMs in 1..3600000 required")
	}
	for _, bound := range spec.Sources {
		if !filepath.IsAbs(bound.Path) || len(bound.SHA256) != 64 {
			return nil, errors.New("source requires absolute path and SHA-256")
		}
	}
	if len(sourceDrift(spec.Sources)) != 0 {
		return nil, errors.New("source fingerprint mismatch")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(nonce[:])
	dir := filepath.Join(directory, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	out, err := os.OpenFile(filepath.Join(dir, "stdout"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	errout, err := os.OpenFile(filepath.Join(dir, "stderr"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		_ = out.Close()
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(spec.TimeoutMS)*time.Millisecond)
	current := &run{id: id, done: make(chan struct{}), cancel: cancel}
	var input io.ReadCloser
	if spec.OpenInput {
		input, current.input = io.Pipe()
	}
	outHash, errHash := sha256.New(), sha256.New()
	started := time.Now().UTC()
	// 专用验证器不提前延长已退出后代的进程对象寿命；原 Job 和已持有句柄证明保持完整。
	owner, err := process.StartOwned(ctx, process.Spec{Path: spec.Path, Args: spec.Args, Cwd: spec.Cwd, Env: environment(spec.Env), WindowsObserveAtJoin: runtime.GOOS == "windows"}, input, io.MultiWriter(out, outHash), io.MultiWriter(errout, errHash))
	if err != nil {
		cancel()
		current.closeInput()
		_ = out.Close()
		_ = errout.Close()
		return nil, err
	}
	// 命令、输入指纹和环境键保留在私有证据中；环境值不落日志。
	request := map[string]any{"path": spec.Path, "args": spec.Args, "cwd": spec.Cwd, "timeoutMs": spec.TimeoutMS, "openInput": spec.OpenInput, "sources": spec.Sources, "startedAt": started, "id": id}
	if err := exclusiveJSON(filepath.Join(dir, "request.json"), request); err != nil {
		cancel()
		_, _ = owner.Wait()
		_ = owner.Close()
		_ = out.Close()
		_ = errout.Close()
		return nil, err
	}
	go func() {
		defer close(current.done)
		defer cancel()
		termination, waitErr := owner.Wait()
		closeErr := owner.Close()
		current.closeInput()
		streamErr := errors.Join(out.Sync(), errout.Sync(), out.Close(), errout.Close())
		verification := "passed"
		if termination.ChildExit != 0 {
			verification = "failed"
		}
		resourcesClean := termination.ReadersJoined && termination.InputJoined && termination.OwnedTreeGone && termination.CleanupError == nil && streamErr == nil
		if runtime.GOOS == "windows" {
			resourcesClean = resourcesClean && termination.JobProof != nil && termination.JobProof.ResourceClean && termination.JobProof.JobClosed
		}
		if termination.State != "exited-clean" || !resourcesClean || (waitErr != nil && termination.ChildExit == 0) {
			verification = "unprovable"
		}
		if resourcesClean && termination.State == "timed-out-clean" {
			verification = "timed-out"
		} else if resourcesClean && termination.State == "cancelled-clean" {
			verification = "cancelled"
		}
		drift := sourceDrift(spec.Sources)
		if len(drift) != 0 {
			verification = "source-drift"
		}
		current.result = result{ID: id, Done: true, Verification: verification, Termination: termination, WaitError: errorText(waitErr), CloseError: errorText(errors.Join(closeErr, streamErr)), SourceDrift: drift, Stdout: outputFile{Path: out.Name(), SHA256: hex.EncodeToString(outHash.Sum(nil))}, Stderr: outputFile{Path: errout.Name(), SHA256: hex.EncodeToString(errHash.Sum(nil))}, ResultPath: filepath.Join(dir, "result.json"), StartedAt: started, CompletedAt: time.Now().UTC()}
		current.persistError = exclusiveJSON(current.result.ResultPath, current.result)
	}()
	return current, nil
}

func (r *run) closeInput() {
	if r.input != nil {
		_ = r.input.Close()
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func exclusiveJSON(file string, value any) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(f).Encode(value), f.Sync(), f.Close())
}

func environment(overrides map[string]string) []string {
	keys := []string{"SystemRoot", "SystemDrive", "WINDIR", "COMSPEC", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "PATH", "PATHEXT", "GOTOOLCHAIN", "GOROOT", "GOCACHE", "GOMODCACHE", "GOPROXY", "GOWORK", "AIOS_ICU_LIBRARY_DIR", "CI"}
	env := []string{}
	for _, key := range keys {
		value, exists := os.LookupEnv(key)
		if override, ok := overrides[key]; ok {
			value, exists = override, true
		}
		if exists {
			env = append(env, fmt.Sprintf("%s=%s", key, value))
		}
	}
	return env
}
