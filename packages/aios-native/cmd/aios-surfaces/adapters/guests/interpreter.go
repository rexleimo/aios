package guests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	guest "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type BoundFile struct {
	Path, SHA256 string
}

func Bind(file string) (BoundFile, error) {
	if !filepath.IsAbs(file) {
		return BoundFile{}, fmt.Errorf("external interpreter file must be absolute")
	}
	bytes, err := os.ReadFile(file)
	if err != nil {
		return BoundFile{}, err
	}
	hash := sha256.Sum256(bytes)
	return BoundFile{Path: file, SHA256: hex.EncodeToString(hash[:])}, nil
}

// Interpreter accepts only the dedicated external guest worker and its codec.
// Identity is checked before/after execution, never resolved from ambient PATH.
type Interpreter struct {
	Executable, Worker, Graph BoundFile
	Cwd                       string
	Env                       []string
	// AfterLoad observes the dedicated worker's load barrier. It receives no
	// guest data and may cancel the caller context; it supplies no business result.
	AfterLoad func()
}

type loadObserver struct {
	output   bytes.Buffer
	callback func()
	observed bool
}

func (w *loadObserver) Write(raw []byte) (int, error) {
	n, err := w.output.Write(raw)
	if !w.observed && bytes.Contains(w.output.Bytes(), []byte("AIOS_GUEST_SOURCE_LOADED\n")) {
		w.observed = true
		if w.callback != nil {
			w.callback()
		}
	}
	return n, err
}

func (i Interpreter) verify() error {
	if filepath.Base(i.Worker.Path) != "worker.mjs" || filepath.Base(i.Graph.Path) != "graph.mjs" || filepath.Dir(i.Worker.Path) != filepath.Dir(i.Graph.Path) {
		return fmt.Errorf("external guest worker closure is invalid")
	}
	if i.Env == nil {
		return fmt.Errorf("external guest environment must be captured explicitly")
	}
	for _, file := range []BoundFile{i.Executable, i.Worker, i.Graph} {
		actual, err := Bind(file.Path)
		if err != nil {
			return err
		}
		if file.SHA256 == "" || actual.SHA256 != file.SHA256 {
			return fmt.Errorf("external guest dependency identity changed: %s", file.Path)
		}
	}
	return nil
}

func (i Interpreter) Execute(ctx context.Context, request guest.PrimitiveRequest) (guest.PrimitiveResult, guest.Lifecycle, error) {
	var result guest.PrimitiveResult
	life := guest.Lifecycle{}
	if err := i.verify(); err != nil {
		return result, life, err
	}
	raw, err := json.Marshal(request)
	if err != nil {
		return result, life, err
	}
	var stdout bytes.Buffer
	stderr := loadObserver{callback: i.AfterLoad}
	run, err := process.StartOwned(ctx, process.Spec{Path: i.Executable.Path, Args: []string{i.Worker.Path}, Cwd: i.Cwd, Env: i.Env}, io.NopCloser(bytes.NewReader(raw)), &stdout, &stderr)
	if err != nil {
		var settled interface {
			error
			StartupSettlement() (bool, process.Termination)
		}
		if errors.As(err, &settled) {
			attempted, proof := settled.StartupSettlement()
			life.State, life.ReadersJoined, life.InputJoined, life.OwnedTreeGone = proof.State, proof.ReadersJoined, proof.InputJoined, proof.OwnedTreeGone
			life.Proof, _ = json.Marshal(struct {
				Attempted   bool                `json:"attempted"`
				Termination process.Termination `json:"termination"`
			}{attempted, proof})
		}
		return result, life, err
	}
	termination, waitErr := run.Wait()
	life.State, life.ReadersJoined, life.InputJoined, life.OwnedTreeGone = termination.State, termination.ReadersJoined, termination.InputJoined, termination.OwnedTreeGone
	life.Proof, _ = json.Marshal(termination)
	if err := i.verify(); err != nil {
		return result, life, err
	}
	if ctx.Err() != nil {
		return result, life, ctx.Err()
	}
	if waitErr != nil {
		return result, life, fmt.Errorf("external guest process failed: %w: %s", waitErr, stderr.output.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return result, life, fmt.Errorf("external guest protocol: %w", err)
	}
	return result, life, nil
}
