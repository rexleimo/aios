package store_test

import (
	"context"
	"fmt"
	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func parse(t *testing.T, b []byte) d.Value {
	t.Helper()
	v, e := j.Parse(b)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func encoded(v d.Value) string {
	b, e := j.Stringify(v, 0)
	if e != nil {
		panic(e)
	}
	return string(b)
}
func replace(v d.Value, data, workspace string) d.Value {
	switch v.Kind {
	case j.String:
		v = d.S(strings.ReplaceAll(strings.ReplaceAll(v.Text, "@DATA@", data), "@WORKSPACE@", workspace))
	case j.Array:
		for i, x := range v.Items {
			v.Items[i] = replace(x, data, workspace)
		}
	case j.Object:
		for _, k := range v.Keys() {
			v.Set(k, replace(v.Get(k), data, workspace))
		}
	}
	return v
}

type faultFiles struct {
	storage.OSFiles
	root   string
	faults d.Value
}

func (f faultFiles) check(op, p string) error {
	rel, _ := filepath.Rel(f.root, p)
	rel = filepath.ToSlash(rel)
	for _, x := range f.faults.Items {
		if x.Get("op").Text == op && (x.Get("file").Text == rel || x.Get("file").Text == "*") {
			return fmt.Errorf("synthetic %s: %s %s", x.Get("code").Text, op, rel)
		}
	}
	return nil
}
func (f faultFiles) Read(p string) ([]byte, error) {
	if e := f.check("readFile", p); e != nil {
		return nil, e
	}
	return f.OSFiles.Read(p)
}
func (f faultFiles) Write(p string, b []byte) error {
	if e := f.check("writeFile", p); e != nil {
		return e
	}
	return f.OSFiles.Write(p, b)
}
func (f faultFiles) Append(p string, b []byte) error {
	if e := f.check("appendFile", p); e != nil {
		return e
	}
	return f.OSFiles.Append(p, b)
}
func (f faultFiles) List(p string) ([]string, error) {
	if e := f.check("readdir", p); e != nil {
		return nil, e
	}
	return f.OSFiles.List(p)
}
func (f faultFiles) RemoveTree(p string) error {
	if e := f.check("rm", p); e != nil {
		return e
	}
	return f.OSFiles.RemoveTree(p)
}
func (f faultFiles) Ensure(p string) error {
	if e := f.check("mkdir", p); e != nil {
		return e
	}
	return f.OSFiles.Ensure(p)
}
func (f faultFiles) Unlink(p string) error {
	if e := f.check("unlink", p); e != nil {
		return e
	}
	return f.OSFiles.Unlink(p)
}
func seed(t *testing.T, c d.Value, data, workspace string) {
	t.Helper()
	for _, row := range c.Get("seed").Items {
		file := row.Get("file").Text
		p := filepath.Join(data, file)
		if strings.HasPrefix(file, "@WORKSPACE@") {
			p = strings.ReplaceAll(file, "@WORKSPACE@", workspace)
		}
		if e := os.MkdirAll(filepath.Dir(p), 0777); e != nil {
			t.Fatal(e)
		}
		var text string
		switch {
		case row.Get("rows").Kind == j.Array:
			for _, v := range row.Get("rows").Items {
				text += encoded(replace(v, data, workspace)) + "\n"
			}
		case row.Get("value").Kind != j.Undefined:
			text = encoded(replace(row.Get("value"), data, workspace))
		default:
			text = row.Get("text").Text
			text = strings.ReplaceAll(text, "@WORKSPACE@", strings.Trim(encoded(d.S(workspace)), "\""))
		}
		if e := os.WriteFile(p, []byte(text), 0666); e != nil {
			t.Fatal(e)
		}
	}
}
func path(v d.Value, p string) d.Value {
	for _, k := range strings.Split(p, ".") {
		v = v.Get(k)
	}
	return v
}
func subset(t *testing.T, actual, want d.Value) {
	t.Helper()
	if want.Kind == j.Object {
		for _, k := range want.Keys() {
			subset(t, actual.Get(k), want.Get(k))
		}
		return
	}
	if want.Kind == j.Array {
		if len(actual.Items) != len(want.Items) {
			t.Fatalf("array length: actual=%s want=%s", encoded(actual), encoded(want))
		}
		for i, w := range want.Items {
			subset(t, actual.Items[i], w)
		}
		return
	}
	if encoded(actual) != encoded(want) {
		t.Fatalf("actual=%s want=%s", encoded(actual), encoded(want))
	}
}
func assert(t *testing.T, actual, expect d.Value) {
	t.Helper()
	if want := expect.Get("equals"); want.Kind != j.Undefined {
		if encoded(actual) != encoded(want) {
			t.Fatalf("actual=%s\nwant=%s", encoded(actual), encoded(want))
		}
	}
	if want := expect.Get("subset"); want.Kind != j.Undefined {
		subset(t, actual, want)
	}
	for _, k := range expect.Get("paths").Keys() {
		subset(t, path(actual, k), expect.Get("paths").Get(k))
	}
	for _, k := range expect.Get("keys").Keys() {
		keys := []d.Value{}
		for _, s := range path(actual, k).Keys() {
			keys = append(keys, d.S(s))
		}
		subset(t, d.A(keys...), expect.Get("keys").Get(k))
	}
	thrown := actual.Get("thrown").Get("message")
	if want := expect.Get("throws"); want.Kind != j.Undefined {
		subset(t, thrown, want)
	}
	if want := expect.Get("throwsContains"); want.Kind != j.Undefined {
		if !strings.Contains(thrown.Text, want.Text) {
			t.Fatalf("throw=%s want contains=%s", encoded(actual), encoded(want))
		}
	}
}
func outcome(v d.Value, e error) d.Value {
	if e != nil {
		return d.O(d.F("thrown", d.O(d.F("message", d.S(e.Error())))))
	}
	r := d.O(d.F("returned", v))
	b, _ := j.Stringify(r, 0)
	r, _ = j.Parse(b)
	return r
}
func invoke(s *storage.Store, h wire.Handler, method string, args d.Value) (d.Value, error) {
	a := func(i int) d.Value {
		if i < len(args.Items) {
			return args.Items[i]
		}
		return d.U
	}
	switch method {
	case "readLogs":
		return s.ReadLogs(a(0))
	case "searchLogs":
		return s.SearchLogs(a(0))
	case "getTimeline":
		return s.GetTimeline(a(0))
	case "createSession":
		return s.CreateSession(a(0))
	case "writeLog":
		return s.WriteLog(a(0))
	case "flushPendingTraces":
		return s.FlushPendingTraces()
	case "readEvents":
		return s.ReadEvents(a(0))
	case "getTrace":
		return s.GetTrace(a(0))
	case "listTraces":
		return s.ListTraces(a(0))
	case "getSession":
		return s.GetSession(a(0))
	case "clearLogs":
		return s.ClearLogs(a(0))
	case "getHealth":
		return s.GetHealth()
	case "recordEvent":
		return s.RecordEvent(a(0))
	case "recordInstrument":
		return s.RecordInstrument(a(0), a(1))
	case "cleanupInstruments":
		return h.Call(context.Background(), "debug_hub.cleanup_instruments", d.O(d.F("sessionId", a(0)), d.F("workspace", a(1)), d.F("dryRun", a(2))))
	}
	return d.U, fmt.Errorf("Unimplemented test fixture method %s", method)
}
func TestFrozenStoreToolHTTP(t *testing.T) {
	b, e := os.ReadFile("inventory.json")
	if e != nil {
		t.Fatal(e)
	}
	inventory := parse(t, b)
	for _, original := range inventory.Get("cases").Items {
		seam := original.Get("seam").Text
		if seam != "tool" && seam != "store" && seam != "http" {
			continue
		}
		t.Run(original.Get("id").Text, func(t *testing.T) {
			temp := t.TempDir()
			data, workspace := filepath.Join(temp, "synthetic-debug-store"), filepath.Join(temp, "synthetic-debug-workspace")
			seed(t, original, data, workspace)
			c := replace(original, data, workspace)
			fs := faultFiles{root: data, faults: c.Get("faults")}
			s := storage.New(storage.Config{DataDir: data, Files: fs, Now: func() time.Time { return time.UnixMilli(1793534400000).UTC() }, UUID: func() string { return "00000000-0000-4000-8000-000000000001" }})
			defer s.Close()
			captures := 0
			h := wire.Handler{Store: s, Cleanup: instrument.Config{Files: fs, Cwd: workspace, Execute: func(context.Context, instrument.Invocation) instrument.Result { captures++; return instrument.Result{} }}}
			if seam == "http" {
				body := c.Get("body")
				raw := ""
				if body.Kind == j.String {
					raw = body.Text
				} else if body.Kind != j.Undefined {
					raw = encoded(body)
				}
				req := httptest.NewRequest(c.Get("method").Text, c.Get("url").Text, strings.NewReader(raw))
				rec := httptest.NewRecorder()
				handler := api.Handler{Store: s, Events: api.NewEventBus(), Asset: app.UI}
				handler.ServeHTTP(rec, req)
				expect := c.Get("expect")
				if rec.Code != int(expect.Get("status").Num) {
					t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
				}
				if b := expect.Get("body"); b.Kind != j.Undefined && rec.Body.String() != b.Text {
					t.Fatalf("actual=%s\nwant=%s", rec.Body.String(), b.Text)
				}
				if c.Get("asset").Bool {
					b, _ := app.UI()
					if rec.Body.String() != string(b) || rec.Header().Get("Content-Type") != "text/html" {
						t.Fatal("asset bytes/type")
					}
				} else if rec.Header().Get("Content-Type") != "application/json" {
					t.Fatal("content type")
				}
				if c.Get("bodyContains").Truthy() && !strings.Contains(rec.Body.String(), c.Get("bodyContains").Text) {
					t.Fatal(rec.Body.String())
				}
				if c.Get("bodyPaths").Kind == j.Object {
					actual := parse(t, rec.Body.Bytes())
					for _, k := range c.Get("bodyPaths").Keys() {
						subset(t, path(actual, k), c.Get("bodyPaths").Get(k))
					}
				}
				return
			}
			var v d.Value
			var e error
			if seam == "tool" {
				v, e = h.Call(context.Background(), c.Get("tool").Text, c.Get("args"))
			} else {
				v, e = invoke(s, h, c.Get("method").Text, c.Get("args"))
			}
			actual := outcome(v, e)
			assert(t, actual, c.Get("expect"))
			for _, p := range c.Get("absent").Items {
				if path(actual, p.Text).Kind != j.Undefined {
					t.Fatalf("must omit %s", p.Text)
				}
			}
			for _, after := range c.Get("after").Items {
				v, e = invoke(s, h, after.Get("method").Text, after.Get("args"))
				assert(t, outcome(v, e), after.Get("expect"))
			}
			if expected := c.Get("expectedFile"); expected.Truthy() {
				file := expected.Get("file").Text
				raw, e := os.ReadFile(file)
				if e != nil || string(raw) != expected.Get("text").Text {
					t.Fatalf("file=%q error=%v", raw, e)
				}
			}
			if count := c.Get("expectedCaptureCount"); count.Kind != j.Undefined && captures != int(count.Num) {
				t.Fatalf("capture count=%d", captures)
			}
			if count := c.Get("expectedStateCount"); count.Kind != j.Undefined {
				if _, e := os.Stat(data); !os.IsNotExist(e) {
					t.Fatal("lazy read created store")
				}
			}
		})
	}
}
