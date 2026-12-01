package store_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type oracle struct {
	t      *testing.T
	mu     sync.Mutex
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Scanner
	stderr bytes.Buffer
	closed bool
	clock  func() time.Time
	env    map[string]string
}

func startOracle(t *testing.T, clock func() time.Time, env map[string]string) *oracle {
	t.Helper()
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "mcp-server", "src", "contextdb", "store", "core.ts")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("repository missing")
		}
		root = parent
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	cmd := exec.CommandContext(ctx, "node", filepath.Join(root, "mcp-server", "node_modules", "tsx", "dist", "cli.mjs"), "oracle.mts")
	cmd.Env = append(os.Environ(), "NODE_NO_WARNINGS=1")
	o := &oracle{t: t, cmd: cmd, clock: clock, env: env}
	cmd.Stderr = &o.stderr
	o.in, err = cmd.StdinPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	o.out = bufio.NewScanner(stdout)
	o.out.Buffer(make([]byte, 4096), 8*1024*1024)
	if err = cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		o.mu.Lock()
		if !o.closed {
			o.closed = true
			_ = o.in.Close()
			if err := o.cmd.Wait(); err != nil {
				t.Errorf("oracle exit: %v %s", err, o.stderr.String())
			}
		}
		o.mu.Unlock()
		cancel()
	})
	return o
}
func (o *oracle) call(action string, options contextdb.Record) (any, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return nil, fmt.Errorf("oracle closed")
	}
	request, err := text16.Marshal(contextdb.Record{"action": action, "options": options, "now": o.clock().UTC().Format("2006-01-02T15:04:05.000Z"), "env": o.env})
	if err != nil {
		return nil, err
	}
	// Keep this test RPC one physical line through Node's input wrapper. JSON
	// escapes preserve identical UTF-16 units; canonical store files are not
	// rewritten by this transport-only projection.
	request = bytes.ReplaceAll(request, []byte("\u2028"), []byte(`\u2028`))
	request = bytes.ReplaceAll(request, []byte("\u2029"), []byte(`\u2029`))
	if _, err := o.in.Write(append(request, '\n')); err != nil {
		return nil, err
	}
	if !o.out.Scan() {
		return nil, fmt.Errorf("oracle stopped: %v %s", o.out.Err(), o.stderr.String())
	}
	var response struct {
		Result    any    `json:"result"`
		Error     string `json:"error"`
		Stack     string `json:"stack"`
		InputLine string `json:"inputLine"`
	}
	if err := text16.Unmarshal(o.out.Bytes(), &response); err != nil {
		return nil, fmt.Errorf("oracle decode: %w: %s", err, o.out.Text())
	}
	if response.Error != "" {
		return nil, fmt.Errorf("oracle %s: %s; %q; input %q", action, response.Error, response.Stack, response.InputLine)
	}
	return response.Result, nil
}
func (o *oracle) must(action string, options contextdb.Record) any {
	o.t.Helper()
	result, err := o.call(action, options)
	if err != nil {
		o.t.Fatal(err)
	}
	return result
}
func equalJSON(t *testing.T, got, want any) {
	t.Helper()
	a, err := text16.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, err := text16.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var x, y any
	if err := text16.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := text16.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(x, y) {
		t.Fatalf("JSON mismatch\ngot:  %q\nwant: %q", a, b)
	}
}
func record(v any) contextdb.Record {
	if v == nil {
		return nil
	}
	return v.(map[string]any)
}
func decode(v any, out any) error {
	raw, err := text16.Marshal(v)
	if err != nil {
		return err
	}
	return text16.Unmarshal(raw, out)
}

// tsIndex is a test-only adapter to the actual shipped TS SQLite implementation.
// It verifies canonical Go store behavior against real SQLite rows. It is not
// evidence that the independent native SQLite driver has been integrated.
type tsIndex struct {
	o    *oracle
	path string
}

func (i *tsIndex) run(ctx context.Context, action string, options contextdb.Record) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if options == nil {
		options = contextdb.Record{}
	}
	options["path"] = i.path
	return i.o.call("index."+action, options)
}
func (i *tsIndex) Ensure(ctx context.Context) error { _, err := i.run(ctx, "ensure", nil); return err }
func (i *tsIndex) Recreate(ctx context.Context) error {
	_, err := i.run(ctx, "recreate", nil)
	return err
}
func (i *tsIndex) UpsertSession(ctx context.Context, row contextdb.Record) error {
	_, err := i.run(ctx, "session", contextdb.Record{"row": row})
	return err
}
func (i *tsIndex) UpsertEvent(ctx context.Context, row contextdb.Record) error {
	_, err := i.run(ctx, "event", contextdb.Record{"row": row})
	return err
}
func (i *tsIndex) UpsertCheckpoint(ctx context.Context, row contextdb.Record) error {
	_, err := i.run(ctx, "checkpoint", contextdb.Record{"row": row})
	return err
}
func (i *tsIndex) LatestSession(ctx context.Context, agent, project string) (contextdb.Record, error) {
	value, err := i.run(ctx, "latest", contextdb.Record{"agent": agent, "project": project})
	if err != nil {
		return nil, err
	}
	return record(value), nil
}
func (i *tsIndex) IndexedSeqs(ctx context.Context, id string) (contextdb.IndexedSeqs, error) {
	v, err := i.run(ctx, "seqs", contextdb.Record{"sessionId": id})
	var result contextdb.IndexedSeqs
	if err == nil {
		err = decode(v, &result)
	}
	return result, err
}
func searchOptions(options contextdb.SearchOptions) contextdb.Record {
	return contextdb.Record{"project": options.Project, "sessionId": options.SessionID, "role": options.Role, "query": options.Query, "kinds": options.Kinds, "refs": options.Refs, "statuses": options.Statuses, "limit": options.Limit}
}
func (i *tsIndex) SearchEvents(ctx context.Context, options contextdb.SearchOptions) ([]contextdb.Record, error) {
	v, err := i.run(ctx, "events", searchOptions(options))
	var result []contextdb.Record
	if err == nil {
		err = decode(v, &result)
	}
	return result, err
}
func (i *tsIndex) SearchCheckpoints(ctx context.Context, options contextdb.SearchOptions) ([]contextdb.Record, error) {
	v, err := i.run(ctx, "checkpoints", searchOptions(options))
	var result []contextdb.Record
	if err == nil {
		err = decode(v, &result)
	}
	return result, err
}
func (i *tsIndex) EventByID(ctx context.Context, id string) (contextdb.Record, error) {
	v, err := i.run(ctx, "byId", contextdb.Record{"eventId": id})
	if err != nil {
		return nil, err
	}
	return record(v), nil
}
func (i *tsIndex) Counts(ctx context.Context) (contextdb.IndexCounts, error) {
	v, err := i.run(ctx, "counts", nil)
	var result contextdb.IndexCounts
	if err == nil {
		err = decode(v, &result)
	}
	return result, err
}
func (i *tsIndex) Close() error { _, err := i.run(context.Background(), "close", nil); return err }
