package http_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}

func TestBatchSSESchedule(t *testing.T) {
	subscribed := make(chan struct{}, 1)
	events := api.NewEventBus()
	events.OnSubscribe = func() { subscribed <- struct{}{} }
	r := start(t, app.Config{Port: 0, Events: events})
	conn := connect(t, r.Port())
	_, _ = io.WriteString(conn, "GET /api/events HTTP/1.1\r\nHost: fixture\r\n\r\n")
	<-subscribed
	var observed []string
	events.OnEmit = func(v d.Value) {
		rows, err := r.Store.ReadLogs(d.U)
		if err != nil || len(rows.Items) != len(observed)+1 {
			t.Error("batch event preceded append", rows, err)
		}
		observed = append(observed, v.Get("id").Text)
	}
	body := `[{"id":"first","timestamp":1,"level":"info","message":"<>&"},null,{"id":"second","timestamp":2,"level":"warn","message":"second"}]`
	response, err := http.Post(fmt.Sprintf("http://127.0.0.1:%d/api/logs", r.Port()), "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if string(raw) != `{"success":true,"count":2,"skipped":1}` || strings.Join(observed, ",") != "first,second" {
		t.Fatal("reply preceded ordered events", string(raw), observed)
	}
	stream, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stream.Body)
	for _, want := range []string{"data: {\"id\":\"first\",\"timestamp\":1,\"level\":\"info\",\"message\":\"<>&\"}\n", "\n", "data: {\"id\":\"second\",\"timestamp\":2,\"level\":\"warn\",\"message\":\"second\"}\n", "\n"} {
		line, err := reader.ReadString('\n')
		if err != nil || line != want {
			t.Fatal("batch SSE bytes", line, err, want)
		}
	}
	_ = r.Close()
	_ = stream.Body.Close()
}

type blockedAppend struct {
	storage.OSFiles
	entered, release chan struct{}
	once             sync.Once
}

type observedBroken struct {
	once    sync.Once
	entered chan struct{}
}

func (b *observedBroken) Write(p []byte) (int, error) {
	b.once.Do(func() { close(b.entered) })
	return broken{}.Write(p)
}

func (f *blockedAppend) Append(p string, data []byte) error {
	if filepath.Base(filepath.Dir(p)) == "events" {
		f.once.Do(func() { close(f.entered); <-f.release })
	}
	return f.OSFiles.Append(p, data)
}

func TestLifecycleOwnedChildFixture(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "--debug-lifecycle-owned" || i+2 >= len(os.Args) {
			continue
		}
		root, nonce := os.Args[i+1], os.Args[i+2]
		staged := filepath.Join(root, "ready.tmp")
		if err := os.WriteFile(staged, []byte(nonce), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(staged, filepath.Join(root, "ready")); err != nil {
			t.Fatal(err)
		}
		for {
			if _, err := os.Stat(filepath.Join(root, "release")); err == nil {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func TestBrokenOutputSettlesAllOwnedWork(t *testing.T) {
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "foreign-alive") }))
	defer foreign.Close()
	root := t.TempDir()
	files := &blockedAppend{entered: make(chan struct{}), release: make(chan struct{})}
	defer func() {
		select {
		case <-files.release:
		default:
			close(files.release)
		}
		_ = os.WriteFile(filepath.Join(root, "release"), nil, 0600)
	}()
	nonce := fmt.Sprintf("lifecycle-%d-%d", os.Getpid(), time.Now().UnixNano())
	events := api.NewEventBus()
	subscribed := make(chan struct{}, 1)
	events.OnSubscribe = func() { subscribed <- struct{}{} }
	r := start(t, app.Config{Port: 0, Events: events, Store: storage.Config{Files: files}, Cleanup: instrument.Config{Execute: func(ctx context.Context, in instrument.Invocation) instrument.Result {
		in.Program, in.Args, in.Cwd = os.Args[0], []string{"-test.run=^TestLifecycleOwnedChildFixture$", "--", "--debug-lifecycle-owned", root, nonce}, root
		return instrument.Execute(ctx, in)
	}}})
	_, err := r.Store.CreateSession(d.O(d.F("sessionId", d.S("s")), d.F("objective", d.S("preserve"))))
	if err != nil {
		t.Fatal(err)
	}
	conn := connect(t, r.Port())
	_, _ = io.WriteString(conn, "GET /api/events HTTP/1.1\r\nHost: fixture\r\n\r\n")
	<-subscribed
	in, writer := io.Pipe()
	done := make(chan error, 1)
	output := &observedBroken{entered: make(chan struct{})}
	go func() { done <- r.Serve(context.Background(), in, output) }()
	_, _ = io.WriteString(writer, "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"debug_hub.record_event\",\"arguments\":{\"message\":\"accepted\",\"sessionId\":\"s\"}}}\n")
	<-files.entered
	_, _ = io.WriteString(writer, "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"debug_hub.cleanup_instruments\",\"arguments\":{\"sessionId\":\"child\",\"workspace\":\"owned\"}}}\n")
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(filepath.Join(root, "ready"))
		if err == nil {
			if string(data) != nonce {
				t.Fatal("child identity mismatch")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("actual owned child did not handshake")
		}
		time.Sleep(time.Millisecond)
	}
	_, _ = io.WriteString(writer, "{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"ping\"}\n")
	<-output.entered
	// Broken stdout must not return while accepted filesystem and child work remain.
	select {
	case err := <-done:
		t.Fatal("returned before owned work settled", err)
	default:
	}
	close(files.release)
	_ = os.WriteFile(filepath.Join(root, "release"), nil, 0600)
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "broken stdout") {
			t.Fatal(err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("owned work was not joined")
	}
	_ = writer.Close()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := r.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if events.Subscribers() != 0 {
		t.Fatal("SSE remained owned")
	}
	rows, err := r.Store.ReadEvents(d.U)
	if err != nil || len(rows.Items) != 1 {
		t.Fatal("accepted event was lost", rows, err)
	}
	session, err := r.Store.GetSession(d.S("s"))
	if err != nil || session.Get("status").Text != "active" {
		t.Fatal("shutdown rewrote session status", session, err)
	}
	c, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", r.Port()), 50*time.Millisecond)
	if err == nil {
		_ = c.Close()
		t.Fatal("owned HTTP remained")
	}
	res, err := http.Get(foreign.URL)
	if err != nil {
		t.Fatal("foreign listener changed", err)
	}
	data, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(data) != "foreign-alive" {
		t.Fatal(string(data))
	}
	t.Log("broken stdout joined accepted append, real process-owned cleanup, HTTP and SSE; foreign listener and active session preserved")
}
