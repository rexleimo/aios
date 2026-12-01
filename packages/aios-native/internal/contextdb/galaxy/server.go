package galaxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Config struct {
	Data       *store.Store
	Project    string
	AssetsRoot string
}

type handler struct {
	config  Config
	guiDir  string
	guiHTML string
}

func NewHandler(config Config) (http.Handler, error) {
	directory := filepath.Join(config.AssetsRoot, "scripts", "lib", "memory", "genealogy-gui")
	html := filepath.Join(directory, "index.html")
	if _, err := os.Stat(html); err != nil {
		return nil, fmt.Errorf("GUI not found at %s. Pass --assets-root <aios-root> or set AIOS_ROOT_DIR.", html)
	}
	return &handler{config: config, guiDir: directory, guiHTML: html}, nil
}

func Run(ctx context.Context, data *store.Store, values map[string]any, output io.Writer) error {
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	assets := data.LookupEnv("AIOS_ROOT_DIR")
	if assets == "" {
		assets = filepath.Clean(filepath.Join(filepath.Dir(binary), "..", ".."))
	}
	if value, ok := values["assets-root"].(string); ok && strings.TrimSpace(value) != "" {
		assets, err = filepath.Abs(value)
		if err != nil {
			return err
		}
	}
	project := filepath.Base(data.WorkspaceRoot)
	if value, ok := values["project"].(string); ok {
		project = value
	}
	config := Config{Data: data, AssetsRoot: assets, Project: project}
	web, err := NewHandler(config)
	if err != nil {
		return err
	}
	if values["smoke"] == true {
		page, err := os.ReadFile(web.(*handler).guiHTML)
		if err != nil {
			return err
		}
		graph, err := query.Genealogy(ctx, data, contextdb.Record{"project": project, "limit": 40, "includeEvents": false})
		if err != nil {
			return err
		}
		encoded, err := text16.MarshalIndent(contextdb.Record{
			"ok": true, "workspaceRoot": data.WorkspaceRoot, "assetsRoot": assets, "project": project,
			"guiHtml": web.(*handler).guiHTML, "htmlBytes": len(text16.DecodeUTF8(page)), "graph": graph,
		}, "", "  ")
		if err != nil {
			return err
		}
		_, err = output.Write(append(encoded, '\n'))
		return err
	}
	port := float64(3210)
	if raw, ok := values["port"].(string); ok {
		parsed, parseErr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if strings.TrimSpace(raw) == "" {
			parsed, parseErr = 0, nil
		}
		if parseErr == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			port = parsed
		}
	}
	if port < 0 || port > 65535 || math.Trunc(port) != port {
		return fmt.Errorf("options.port should be >= 0 and < 65536. Received %v", port)
	}
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(int(port)))
	if err != nil {
		return err
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://localhost:%d", actualPort)
	fmt.Fprintf(output, "Memory Galaxy GUI -> %s\n  Workspace: %s\n  Project: %s\n  Assets: %s\n", url, data.WorkspaceRoot, project, assets)
	fmt.Fprint(output, "  API: /api/genealogy?workspace=<path>&project=<name>\n  Sessions: /api/sessions?workspace=<path>\n  File: /api/file?workspace=<path>&file=<rel-path>\nPress Ctrl+C to stop.\n")
	server := &http.Server{Handler: web, ReadHeaderTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	if values["no-open"] != true {
		openBrowser(url, data.WorkspaceRoot)
	}
	select {
	case err := <-finished:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
		}
		<-finished
		return nil
	}
}
