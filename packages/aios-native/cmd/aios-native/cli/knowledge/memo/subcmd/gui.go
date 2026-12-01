package subcmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

type guiFlags struct {
	port       int
	project    string
	open       bool
	assetsRoot string
	smoke      bool
	json       bool
}

func parseGUIFlags(argv []string) (guiFlags, error) {
	f := guiFlags{port: 3210, open: true}
	for i := 1; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			break
		}
		switch {
		case arg == "--no-open":
			f.open = false
		case arg == "--smoke":
			f.smoke = true
		case arg == "--json":
			f.json = true
		case arg == "--port" || strings.HasPrefix(arg, "--port="):
			raw := strings.TrimPrefix(arg, "--port=")
			if arg == "--port" {
				if i+1 >= len(argv) {
					return f, Usage("--port requires a value")
				}
				i++
				raw = argv[i]
			}
			port, err := strconv.Atoi(Trim(raw))
			if err != nil || port < 1 || port > 65535 {
				return f, Usage("--port must be an integer between 1 and 65535")
			}
			f.port = port
		case arg == "--project" || strings.HasPrefix(arg, "--project="):
			raw := strings.TrimPrefix(arg, "--project=")
			if arg == "--project" {
				if i+1 >= len(argv) {
					return f, Usage("--project requires a value")
				}
				i++
				raw = argv[i]
			}
			val := Trim(raw)
			if val == "" || strings.HasPrefix(val, "-") {
				return f, Usage("--project requires a value")
			}
			f.project = val
		case arg == "--assets-root" || strings.HasPrefix(arg, "--assets-root="):
			raw := strings.TrimPrefix(arg, "--assets-root=")
			if arg == "--assets-root" {
				if i+1 >= len(argv) {
					return f, Usage("--assets-root requires a value")
				}
				i++
				raw = argv[i]
			}
			f.assetsRoot = Trim(raw)
		default:
			return f, Usage("Unknown memo gui option: " + arg)
		}
	}
	return f, nil
}

func collectSessions(c *Context) []map[string]any {
	sessionsDir := filepath.Join(c.Store.ContextRoot(true), "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return []map[string]any{}
	}
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	out := make([]map[string]any, 0, len(names))
	for _, id := range names {
		var meta map[string]any
		if raw, err := os.ReadFile(filepath.Join(sessionsDir, id, "meta.json")); err == nil {
			_ = json.Unmarshal(raw, &meta)
		}
		if meta == nil {
			meta = map[string]any{"sessionId": id, "status": "unknown"}
		} else if _, ok := meta["sessionId"]; !ok {
			meta["sessionId"] = id
		}
		out = append(out, meta)
	}
	return out
}

func buildGenealogyPayload(c *Context, project string) (map[string]any, error) {
	storage, err := c.Storage()
	if err != nil {
		return nil, err
	}
	view, err := c.Store.ReadEvents(c.Ctx, store.ReadOptions{
		Storage:           storage,
		Space:             "",
		TolerateMalformed: true,
	})
	if err != nil {
		return nil, err
	}
	sessions := collectSessions(c)
	return map[string]any{
		"ok":            true,
		"workspaceRoot": c.Store.WorkspaceRoot,
		"project":       project,
		"storage":       storage,
		"sessions":      sessions,
		"eventsCount":   len(view.Events),
		"events":        view.Events,
	}, nil
}

func resolveGUIHTML(assetsRoot, workspaceRoot string) (string, string) {
	candidates := []string{}
	if assetsRoot != "" {
		candidates = append(candidates, assetsRoot)
	}
	if envRoot := Trim(os.Getenv("AIOS_ROOT_DIR")); envRoot != "" {
		candidates = append(candidates, envRoot)
	}
	candidates = append(candidates, workspaceRoot)
	for _, root := range candidates {
		file := filepath.Join(root, "scripts", "lib", "memory", "genealogy-gui", "index.html")
		if raw, err := os.ReadFile(file); err == nil {
			return file, string(raw)
		}
	}
	return "", ""
}

func injectGUIConfig(html string, cfg map[string]any) string {
	raw, _ := json.Marshal(cfg)
	escaped := strings.ReplaceAll(string(raw), "<", `\u003c`)
	script := "<script>window.__MEMORY_GALAXY_CONFIG__=" + escaped + ";</script>"
	if strings.Contains(html, "</head>") {
		return strings.Replace(html, "</head>", script+"\n</head>", 1)
	}
	return script + "\n" + html
}

func fallbackGUIHTML(project, workspaceRoot string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en"><head><meta charset="UTF-8"><title>Memory Galaxy · %s</title></head>
<body><h1>Memory Galaxy (Native)</h1><p>Project: %s</p><p>Workspace: %s</p>
<ul><li><a href="/api/genealogy">/api/genealogy</a></li><li><a href="/api/sessions">/api/sessions</a></li><li><a href="/api/health">/api/health</a></li></ul>
</body></html>`, project, project, workspaceRoot)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// GUI executes `aios memo gui [--port N] [--project name] [--no-open] [--smoke] [--json]`
// using a native Go net/http server without spawning Node/tsx.
func GUI(c *Context, argv []string) error {
	f, err := parseGUIFlags(argv)
	if err != nil {
		return err
	}
	project := f.project
	if project == "" {
		project = filepath.Base(c.Store.WorkspaceRoot)
	}
	guiPath, guiHTML := resolveGUIHTML(f.assetsRoot, c.Store.WorkspaceRoot)
	if f.smoke || f.json {
		graph, err := buildGenealogyPayload(c, project)
		if err != nil {
			return err
		}
		return c.PrintJSON(map[string]any{
			"ok":            true,
			"mode":          "native",
			"workspaceRoot": c.Store.WorkspaceRoot,
			"project":       project,
			"port":          f.port,
			"openBrowser":   f.open,
			"guiHtml":       guiPath,
			"htmlBytes":     len(guiHTML),
			"graph":         graph,
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		page := guiHTML
		if page == "" {
			page = fallbackGUIHTML(project, c.Store.WorkspaceRoot)
		}
		page = injectGUIConfig(page, map[string]any{
			"workspaceRoot": c.Store.WorkspaceRoot,
			"project":       project,
		})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":            true,
			"workspaceRoot": c.Store.WorkspaceRoot,
			"project":       project,
		})
	})
	mux.HandleFunc("/api/sessions", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"sessions": collectSessions(c),
		})
	})
	mux.HandleFunc("/api/genealogy", func(w http.ResponseWriter, _ *http.Request) {
		payload, err := buildGenealogyPayload(c, project)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(payload)
	})

	addr := fmt.Sprintf("127.0.0.1:%d", f.port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return &Error{Code: "AIOS_MEMO_GUI_FAILED", Message: fmt.Sprintf("memo gui failed to bind %s: %v", addr, err)}
	}
	actualAddr := ln.Addr().String()
	url := "http://" + actualAddr
	c.Log("Memory Galaxy GUI -> " + url)
	c.Log("  Workspace: " + c.Store.WorkspaceRoot)
	c.Log("  Project: " + project)
	c.Log("  API: /api/genealogy")
	c.Log("  Sessions: /api/sessions")
	c.Log("Press Ctrl+C to stop.")
	if f.open {
		openBrowser(url)
	}

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case <-c.Ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		if err != nil {
			return &Error{Code: "AIOS_MEMO_GUI_FAILED", Message: fmt.Sprintf("memo gui server error: %v", err)}
		}
		return nil
	}
}
