package parity

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type R = contextdb.Record
type oracle struct {
	t        *testing.T
	mu       sync.Mutex
	cmd      *exec.Cmd
	in       io.WriteCloser
	out      *bufio.Scanner
	stderr   bytes.Buffer
	env      map[string]string
	clock    time.Time
	requests []R
}

func start(t *testing.T) *oracle {
	t.Helper()
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "mcp-server", "src", "contextdb", "store", "core.ts")); err == nil {
			break
		}
		p := filepath.Dir(root)
		if p == root {
			t.Fatal("repo root missing")
		}
		root = p
	}
	workspace := t.TempDir()
	o := &oracle{t: t, clock: time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC), env: map[string]string{"AIOS_PROJECT_STATE_DIR": filepath.Join(workspace, "state"), "AIOS_HOME": filepath.Join(workspace, "home"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	o.cmd = exec.CommandContext(ctx, "node", filepath.Join(root, "mcp-server", "node_modules", "tsx", "dist", "cli.mjs"), "oracle.mts")
	o.cmd.Env = append(os.Environ(), "NODE_NO_WARNINGS=1")
	o.cmd.Stderr = &o.stderr
	o.in, err = o.cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := o.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	o.out = bufio.NewScanner(out)
	o.out.Buffer(make([]byte, 4096), 32*1024*1024)
	if err = o.cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = o.in.Close()
		if err := o.cmd.Wait(); err != nil {
			t.Errorf("oracle: %v %s", err, o.stderr.String())
		}
		cancel()
	})
	return o
}
func (o *oracle) call(action string, options R) (any, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	encoded, err := text16.Marshal(R{"action": action, "options": options, "env": o.env, "now": o.clock.Format(time.RFC3339Nano)})
	if err != nil {
		return nil, err
	}
	if _, err := o.in.Write(append(encoded, '\n')); err != nil {
		return nil, err
	}
	if !o.out.Scan() {
		return nil, fmt.Errorf("oracle stopped: %v %s", o.out.Err(), o.stderr.String())
	}
	var reply struct {
		Result any
		Error  string
	}
	if err := text16.Unmarshal(o.out.Bytes(), &reply); err != nil {
		return nil, err
	}
	if reply.Error != "" {
		return nil, fmt.Errorf("%s", reply.Error)
	}
	return reply.Result, nil
}
func (o *oracle) must(action string, options R) any {
	o.t.Helper()
	result, err := o.call(action, options)
	if err != nil {
		o.t.Fatal(err)
	}
	return result
}
func (o *oracle) compare(s *store.Store, name string, input R, actual any, tests ...*testing.T) {
	test := o.t
	if len(tests) > 0 {
		test = tests[0]
	}
	test.Helper()
	raw, err := text16.Marshal(actual)
	if err != nil {
		test.Fatal(err)
	}
	input = clone(input)
	input["workspaceRoot"] = s.WorkspaceRoot
	request := R{"name": name, "input": input, "actualJSON": string(raw)}
	if name == "buildContextPacket" {
		var wire R
		if err := text16.Unmarshal(raw, &wire); err != nil {
			test.Fatal(err)
		}
		if path, ok := wire["outputPath"].(string); ok {
			bytes, err := os.ReadFile(path)
			if err != nil {
				test.Fatal(err)
			}
			request["actualFileHex"] = fmt.Sprintf("%x", bytes)
		}
	}
	if _, err := o.call("compare", request); err != nil {
		test.Fatal(err)
	}
}
func clone(r R) R {
	out := R{}
	for k, v := range r {
		out[k] = v
	}
	return out
}
func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}
func writeJSON(t *testing.T, file string, v any) {
	raw, err := text16.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	put(t, file, string(raw))
}
func lines(rows []R) string {
	var out bytes.Buffer
	for _, row := range rows {
		raw, _ := text16.Marshal(row)
		out.Write(raw)
		out.WriteByte('\n')
	}
	return out.String()
}
func newStore(t *testing.T, o *oracle) *store.Store {
	root := filepath.Dir(o.env["AIOS_PROJECT_STATE_DIR"])
	s, err := store.Open(store.Config{Workspace: root, Env: o.env, Now: func() time.Time { return o.clock }, IndexFactory: func(path string) (contextdb.Index, error) { return &tsIndex{o: o, path: path}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

type tsIndex struct {
	o    *oracle
	path string
}

func (i *tsIndex) run(ctx context.Context, name string, input R) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	input = clone(input)
	if name == "events" || name == "checkpoints" {
		request := clone(input)
		request["action"] = name
		i.o.requests = append(i.o.requests, request)
	}
	input["path"] = i.path
	return i.o.call("index."+name, input)
}
func decode(v any, out any) error {
	raw, err := text16.Marshal(v)
	if err != nil {
		return err
	}
	return text16.Unmarshal(raw, out)
}
func (i *tsIndex) Ensure(c context.Context) error   { _, e := i.run(c, "ensure", nil); return e }
func (i *tsIndex) Recreate(c context.Context) error { _, e := i.run(c, "recreate", nil); return e }
func (i *tsIndex) UpsertSession(c context.Context, r R) error {
	_, e := i.run(c, "session", R{"row": r})
	return e
}
func (i *tsIndex) UpsertEvent(c context.Context, r R) error {
	_, e := i.run(c, "event", R{"row": r})
	return e
}
func (i *tsIndex) UpsertCheckpoint(c context.Context, r R) error {
	_, e := i.run(c, "checkpoint", R{"row": r})
	return e
}
func (i *tsIndex) LatestSession(c context.Context, a, p string) (R, error) {
	v, e := i.run(c, "latest", R{"agent": a, "project": p})
	var r R
	if e == nil {
		e = decode(v, &r)
	}
	return r, e
}
func (i *tsIndex) IndexedSeqs(c context.Context, id string) (contextdb.IndexedSeqs, error) {
	v, e := i.run(c, "seqs", R{"sessionId": id})
	var r contextdb.IndexedSeqs
	if e == nil {
		e = decode(v, &r)
	}
	return r, e
}
func opts(o contextdb.SearchOptions) R {
	return R{"project": o.Project, "sessionId": o.SessionID, "role": o.Role, "query": o.Query, "kinds": o.Kinds, "refs": o.Refs, "statuses": o.Statuses, "limit": o.Limit}
}
func (i *tsIndex) SearchEvents(c context.Context, o contextdb.SearchOptions) ([]R, error) {
	v, e := i.run(c, "events", opts(o))
	var r []R
	if e == nil {
		e = decode(v, &r)
	}
	return r, e
}
func (i *tsIndex) SearchCheckpoints(c context.Context, o contextdb.SearchOptions) ([]R, error) {
	v, e := i.run(c, "checkpoints", opts(o))
	var r []R
	if e == nil {
		e = decode(v, &r)
	}
	return r, e
}
func (i *tsIndex) EventByID(c context.Context, id string) (R, error) {
	v, e := i.run(c, "byId", R{"eventId": id})
	var r R
	if e == nil {
		e = decode(v, &r)
	}
	return r, e
}
func (i *tsIndex) Counts(c context.Context) (contextdb.IndexCounts, error) {
	v, e := i.run(c, "counts", nil)
	var r contextdb.IndexCounts
	if e == nil {
		e = decode(v, &r)
	}
	return r, e
}
func (i *tsIndex) Close() error { _, e := i.run(context.Background(), "close", nil); return e }
func seed(t *testing.T, o *oracle, s *store.Store, id, project string, events, checkpoints []R) {
	input := R{"workspaceRoot": s.WorkspaceRoot, "sessionId": id, "agent": "agent-" + id, "project": project, "goal": "recall database error 中文检索", "tags": []string{"native"}}
	o.must("public", R{"name": "createSession", "input": input})
	paths := s.SessionPaths(id)
	put(t, paths.Events, lines(events))
	put(t, paths.Checkpoints, lines(checkpoints))
	put(t, paths.Summary, "# Session summary\n\n  Synthetic recall database history.  \n")
	o.must("public", R{"name": "rebuildContextIndex", "input": R{"workspaceRoot": s.WorkspaceRoot}})
}
