package embedding

import (
	"context"
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"time"
)

// embeddingFiles is only the invocation-CWD port. Every filesystem operation
// and every durable-format decision remains in the canonical native Store.
type embeddingFiles struct {
	storage.OSFiles
	p    *peer
	root d.Value
}

func (f embeddingFiles) path(s string) string {
	if f.root.Kind != j.String {
		panic(d.TypeError("The \"path\" argument must be of type string. Received " + f.root.JSString()))
	}
	if filepath.IsAbs(s) {
		return s
	}
	cwd, e := f.p.callback(d.O(d.F("action", d.S("cwd"))))
	d.Must(e)
	return cwd.Text + string(os.PathSeparator) + s
}
func (f embeddingFiles) Exists(s string) bool            { return f.OSFiles.Exists(f.path(s)) }
func (f embeddingFiles) Ensure(s string) error           { return f.OSFiles.Ensure(f.path(s)) }
func (f embeddingFiles) Read(s string) ([]byte, error)   { return f.OSFiles.Read(f.path(s)) }
func (f embeddingFiles) Write(s string, b []byte) error  { return f.OSFiles.Write(f.path(s), b) }
func (f embeddingFiles) Append(s string, b []byte) error { return f.OSFiles.Append(f.path(s), b) }
func (f embeddingFiles) List(s string) ([]string, error) { return f.OSFiles.List(f.path(s)) }
func (f embeddingFiles) Unlink(s string) error           { return f.OSFiles.Unlink(f.path(s)) }
func (f embeddingFiles) RemoveTree(s string) error       { return f.OSFiles.RemoveTree(f.path(s)) }
func (p *peer) newStorage(owner string, root d.Value) string {
	id := p.id("store")
	config := storage.Config{DataDir: root.Text, Files: embeddingFiles{p: p, root: root}, Encode: p.serialize, BeginVirtual: func(method string, args []d.Value) func() (d.Value, error) { return p.method(owner, method, args) }}
	config.SetProperty = func(value d.Value, key string, item d.Value) (d.Value, error) {
		return p.callback(d.O(d.F("action", d.S("set-property")), d.F("target", p.values.encode(value)), d.F("key", d.S(key)), d.F("value", p.values.encode(item))))
	}
	config.After = func(delay time.Duration, fn func()) storage.Timer {
		return time.AfterFunc(delay, func() {
			p.mu.Lock()
			p.background.Add(1)
			p.mu.Unlock()
			defer func() { p.background.Add(-1); p.status() }()
			fn()
		})
	}
	s := storage.New(config)
	p.mu.Lock()
	p.stores[id] = s
	p.owners[id] = owner
	p.roots[id] = root
	p.mu.Unlock()
	return id
}
func (p *peer) storageCall(handle, method string, args []d.Value) (d.Value, error) {
	p.mu.Lock()
	s := p.stores[handle]
	root := p.roots[handle]
	p.mu.Unlock()
	if s == nil {
		return d.U, fmt.Errorf("Unknown public Storage handle")
	}
	cwd := ""
	if method == "cleanupInstruments" {
		v, e := p.callback(d.O(d.F("action", d.S("cwd"))))
		if e != nil {
			return d.U, e
		}
		cwd = v.Text
	}
	return wire.PublicCall(context.Background(), s, instrument.Config{Files: embeddingFiles{p: p, root: root}, Cwd: cwd}, method, args...)
}

type publicStore struct {
	p     *peer
	owner string
}

func (s publicStore) call(method string, args ...d.Value) (d.Value, error) {
	return s.p.method(s.owner, method, args)()
}
func (s publicStore) WriteLog(v d.Value) (d.Value, error)   { return s.call("writeLog", v) }
func (s publicStore) ListTraces(v d.Value) (d.Value, error) { return s.call("listTraces", v) }
func (s publicStore) GetTrace(v d.Value) (d.Value, error)   { return s.call("getTrace", v) }
func (s publicStore) SearchLogs(v d.Value) (d.Value, error) { return s.call("searchLogs", v) }
func (s publicStore) GetStats() (d.Value, error)            { return s.call("getStats") }
func (s publicStore) GetHealth() (d.Value, error)           { return s.call("getHealth") }
func (s publicStore) ClearLogs(v d.Value) (d.Value, error)  { return s.call("clearLogs", v) }
