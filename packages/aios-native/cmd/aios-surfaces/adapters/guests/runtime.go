package guests

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

// These are interpreter/codec primitives, not AIOS business modules. Embedding
// binds the worker closure to the same admitted Go source build.
//
//go:embed worker.mjs
var workerSource []byte

//go:embed graph.mjs
var graphSource []byte

type Runtime struct {
	Interpreter Interpreter
	directory   string
}

func OpenRuntime(executable string, environment []string, cwd string) (*Runtime, error) {
	bound, err := Bind(executable)
	if err != nil {
		return nil, fmt.Errorf("external guest interpreter unavailable: %w", err)
	}
	directory, err := os.MkdirTemp("", "aios-external-guest-")
	if err != nil {
		return nil, err
	}
	runtime := &Runtime{directory: directory}
	fail := func(err error) (*Runtime, error) { _ = os.RemoveAll(directory); return nil, err }
	for name, source := range map[string][]byte{"worker.mjs": workerSource, "graph.mjs": graphSource} {
		// Public compiled code only. Private source/arguments travel on stdin;
		// this write makes no Windows private-file permission claim.
		if err := os.WriteFile(filepath.Join(directory, name), source, 0644); err != nil {
			return fail(err)
		}
	}
	worker, err := Bind(filepath.Join(directory, "worker.mjs"))
	if err != nil {
		return fail(err)
	}
	graph, err := Bind(filepath.Join(directory, "graph.mjs"))
	if err != nil {
		return fail(err)
	}
	runtime.Interpreter = Interpreter{Executable: bound, Worker: worker, Graph: graph, Cwd: cwd, Env: append([]string{}, environment...)}
	return runtime, nil
}

// Close is called only after Invoke reports a proven owner settlement or when
// no child was admitted. Unknown lifetime leaves code staged for inspection.
func (r *Runtime) Close() error { return os.RemoveAll(r.directory) }
