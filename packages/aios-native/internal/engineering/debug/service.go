// Package debug owns one debug-hub Store, MCP endpoint, and optional HTTP listener.
package debug

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

//go:embed assets/ui.html assets/tools.json
var assets embed.FS

var parsedTools = func() d.Value {
	b, err := assets.ReadFile("assets/tools.json")
	if err != nil {
		panic(fmt.Sprintf("missing embedded tools.json: %v", err))
	}
	v, err := j.Parse(b)
	if err != nil {
		panic(fmt.Sprintf("invalid embedded tools.json: %v", err))
	}
	return v
}()

type Config struct {
	Port      int
	DataDir   string
	Cwd       string
	Error     io.Writer
	Store     storage.Config
	Cleanup   instrument.Config
	Listen    func(string, string) (net.Listener, error)
	AfterBind func() error
	Events    *api.EventBus
}

type Runtime struct {
	Store     *storage.Store
	Events    *api.EventBus
	Handler   wire.Handler
	API       api.Handler
	server    *http.Server
	listener  net.Listener
	httpDone  chan struct{}
	closeOnce sync.Once
	closeErr  error
	port      int
	owns      bool
	mu        sync.Mutex
	closing   bool
	inputs    map[uint64]io.ReadCloser
	sequence  uint64
	wireWG    sync.WaitGroup
	ctx       context.Context
	cancel    context.CancelFunc
}

func Tools() d.Value        { return parsedTools }
func UI() ([]byte, error)   { return assets.ReadFile("assets/ui.html") }
func ServerInfo() d.Value   { return d.O(d.F("name", d.S("debug-hub")), d.F("version", d.S("0.3.0"))) }
func Capabilities() d.Value { return d.O(d.F("tools", d.O())) }

func Start(ctx context.Context, c Config) (r *Runtime, err error) {
	if c.DataDir == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return nil, e
		}
		c.DataDir = filepath.Join(home, ".debug-hub")
	}
	if c.Cwd == "" {
		c.Cwd, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	if c.Error == nil {
		c.Error = io.Discard
	}
	if c.Listen == nil {
		c.Listen = net.Listen
	}
	if c.Events == nil {
		c.Events = api.NewEventBus()
	}
	c.Store.DataDir = c.DataDir
	c.Cleanup.Cwd = c.Cwd
	if c.Cleanup.Files == nil {
		c.Cleanup.Files = c.Store.Files
	}

	life, cancel := context.WithCancel(ctx)
	r = &Runtime{
		Store:    storage.New(c.Store),
		Events:   c.Events,
		port:     c.Port,
		httpDone: make(chan struct{}),
		inputs:   map[uint64]io.ReadCloser{},
		ctx:      life,
		cancel:   cancel,
	}
	r.Handler = wire.Handler{Store: r.Store, Cleanup: c.Cleanup}
	r.API = api.Handler{Store: r.Store, Events: r.Events, Asset: UI}
	defer func() {
		if err != nil {
			_ = r.Close()
		}
	}()

	if c.Port < 0 || c.Port > 65535 {
		return r, fmt.Errorf("invalid port %d: must be between 0 and 65535", c.Port)
	}
	listener, e := c.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)))
	if e != nil {
		if !api.AddressInUse(e) {
			return r, e
		}
		fmt.Fprintf(c.Error, "⚠ debug-hub HTTP API port %d is already in use; continuing MCP on stdio\n", c.Port)
		close(r.httpDone)
	} else {
		r.listener = listener
		r.owns = true
		r.port = listener.Addr().(*net.TCPAddr).Port
		r.server = &http.Server{Handler: r.API}
		go func() { defer close(r.httpDone); _ = r.server.Serve(listener) }()
	}
	if c.AfterBind != nil {
		if e := c.AfterBind(); e != nil {
			return r, e
		}
	}
	suffix := ""
	if !r.owns {
		suffix = " (existing listener)"
	}
	fmt.Fprintf(c.Error, "✓ debug-hub server started\n  HTTP API:  http://127.0.0.1:%d/api%s\n  Web UI:    http://127.0.0.1:%d%s\n  MCP:       stdio mode\n", r.port, suffix, r.port, suffix)
	return r, nil
}

func (r *Runtime) Port() int { return r.port }

func (r *Runtime) Serve(ctx context.Context, in io.ReadCloser, out io.Writer) error {
	r.mu.Lock()
	if r.closing {
		r.mu.Unlock()
		return errors.New("debug-hub is closed")
	}
	r.sequence++
	key := r.sequence
	r.inputs[key] = in
	r.wireWG.Add(1)
	r.mu.Unlock()
	defer r.wireWG.Done()
	defer func() { r.mu.Lock(); delete(r.inputs, key); r.mu.Unlock() }()

	wireCtx, cancel := context.WithCancel(ctx)
	callbackDone := make(chan struct{})
	stop := context.AfterFunc(r.ctx, func() { defer close(callbackDone); cancel() })
	defer func() {
		if !stop() {
			<-callbackDone
		}
		cancel()
	}()
	return wire.Serve(wireCtx, in, out, wire.Config{Handler: r.Handler.Call, Tools: Tools()})
}

func (r *Runtime) Close() error {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.closing = true
		inputs := make([]io.ReadCloser, 0, len(r.inputs))
		for _, in := range r.inputs {
			inputs = append(inputs, in)
		}
		r.mu.Unlock()
		r.cancel()
		for _, in := range inputs {
			_ = in.Close()
		}
		r.Events.Close()
		if r.server != nil {
			r.closeErr = r.server.Shutdown(context.Background())
		}
		if r.listener != nil {
			_ = r.listener.Close()
		}
		if r.owns {
			<-r.httpDone
		}
		r.wireWG.Wait()
		e := r.Store.Close()
		if r.closeErr == nil {
			r.closeErr = e
		}
	})
	return r.closeErr
}

type Invocation struct {
	Args    []string
	Input   io.ReadCloser
	Output  io.Writer
	Error   io.Writer
	Cwd     string
	DataDir string
}

const usageText = `Usage: aios-native debug-hub [options]

Start the debug-hub HTTP API, Web UI, and stdio MCP server.

Options:
  --port <port>       HTTP API/Web UI port (default: 39200)
  --data-dir <path>   Data storage directory (default: ~/.debug-hub)
  -h, --help          Show this help message
`

type runOptions struct {
	port    int
	dataDir string
	help    bool
}

func parsePort(raw string) (int, error) {
	p, err := strconv.Atoi(raw)
	if err != nil || p < 0 || p > 65535 {
		return 0, fmt.Errorf("invalid --port value %q: must be an integer between 0 and 65535", raw)
	}
	return p, nil
}

func parseRunArgs(args []string, defaultDataDir, cwd string) (runOptions, error) {
	opts := runOptions{port: 39200, dataDir: defaultDataDir}
	dataDirFromFlag := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			opts.help = true
			return opts, nil
		case arg == "--port":
			if i+1 >= len(args) || args[i+1] == "" {
				return opts, errors.New("--port requires a port number")
			}
			p, err := parsePort(args[i+1])
			if err != nil {
				return opts, err
			}
			opts.port = p
			i++
		case strings.HasPrefix(arg, "--port="):
			val := strings.TrimPrefix(arg, "--port=")
			if val == "" {
				return opts, errors.New("--port requires a port number")
			}
			p, err := parsePort(val)
			if err != nil {
				return opts, err
			}
			opts.port = p
		case arg == "--data-dir":
			if i+1 >= len(args) || args[i+1] == "" {
				return opts, errors.New("--data-dir requires a non-empty path")
			}
			opts.dataDir = args[i+1]
			dataDirFromFlag = true
			i++
		case strings.HasPrefix(arg, "--data-dir="):
			val := strings.TrimPrefix(arg, "--data-dir=")
			if val == "" {
				return opts, errors.New("--data-dir requires a non-empty path")
			}
			opts.dataDir = val
			dataDirFromFlag = true
		}
	}
	if dataDirFromFlag && !filepath.IsAbs(opts.dataDir) && cwd != "" {
		opts.dataDir = filepath.Join(cwd, opts.dataDir)
	}
	return opts, nil
}

func Run(ctx context.Context, in Invocation) error {
	opts, err := parseRunArgs(in.Args, in.DataDir, in.Cwd)
	if err != nil {
		return err
	}
	if opts.help {
		if in.Output != nil {
			_, err = io.WriteString(in.Output, usageText)
			return err
		}
		return nil
	}
	r, err := Start(ctx, Config{Port: opts.port, DataDir: opts.dataDir, Cwd: in.Cwd, Error: in.Error})
	if err != nil {
		return err
	}
	serveErr := r.Serve(ctx, in.Input, in.Output)
	closeErr := r.Close()
	if serveErr != nil {
		return serveErr
	}
	return closeErr
}
