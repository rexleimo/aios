package galaxy_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/galaxy"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestGalaxyServesRealGraphAndEnforcesOriginWorkspaceAndFileBoundary(t *testing.T) {
	ctx := context.Background()
	data, err := store.Open(store.Config{Workspace: t.TempDir(), IndexFactory: func(path string) (contextdb.Index, error) { return sqlite.Open(path) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = data.Close() })
	if _, err := data.CreateSession(ctx, contextdb.Record{"agent": "fixture", "project": "fixture", "goal": "graph", "sessionId": "fixture"}); err != nil {
		t.Fatal(err)
	}
	if _, err := data.AppendEvent(ctx, contextdb.Record{"sessionId": "fixture", "role": "user", "text": "deployment evidence", "refs": []string{"README.md"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data.WorkspaceRoot, "README.md"), []byte("referenced evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data.WorkspaceRoot, "unreferenced.txt"), []byte("must remain outside graph reads"), 0644); err != nil {
		t.Fatal(err)
	}
	assets := t.TempDir()
	gui := filepath.Join(assets, "scripts", "lib", "memory", "genealogy-gui")
	if err := os.MkdirAll(gui, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gui, "index.html"), []byte("<!doctype html><head></head><body>Galaxy</body>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gui, "app.js"), []byte("window.galaxyReady=true;"), 0644); err != nil {
		t.Fatal(err)
	}
	handler, err := galaxy.NewHandler(galaxy.Config{Data: data, Project: "fixture", AssetsRoot: assets})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	request := func(method, target, origin string) (int, string, http.Header) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body), response.Header
	}
	status, page, _ := request("GET", "/", "")
	if status != 200 || !strings.Contains(page, "window.__MEMORY_GALAXY_CONFIG__=") || !strings.Contains(page, "Galaxy") {
		t.Fatalf("GUI: %d %s", status, page)
	}
	status, script, headers := request("GET", "/app.js", "")
	if status != 200 || script != "window.galaxyReady=true;" || headers.Get("Content-Type") != "application/javascript; charset=utf-8" {
		t.Fatalf("static script: %d %s %v", status, script, headers)
	}
	status, graph, _ := request("GET", "/api/genealogy?include-events=true", "")
	var decoded contextdb.Record
	if status != 200 || json.Unmarshal([]byte(graph), &decoded) != nil || !strings.Contains(graph, "deployment evidence") {
		t.Fatalf("graph: %d %s", status, graph)
	}
	status, content, _ := request("GET", "/api/file?file=README.md", "")
	if status != 200 || content != "referenced evidence" {
		t.Fatalf("referenced file: %d %s", status, content)
	}
	for _, scenario := range []struct {
		target, origin, body string
		status               int
	}{
		{"/api/file", "", "Missing ?file=", 400},
		{"/api/file?file=../outside.txt", "", "Path traversal denied", 403},
		{"/api/file?file=unreferenced.txt", "", "File is not referenced by the graph", 403},
		{"/api/sessions?workspace=" + url.QueryEscape(t.TempDir()), "", "Workspace not allowed", 403},
		{"/api/sessions", "https://foreign.example", "Forbidden origin", 403},
		{"/missing.js", "", "Not found", 404},
	} {
		status, body, _ := request("GET", scenario.target, scenario.origin)
		if status != scenario.status || body != scenario.body {
			t.Errorf("%s: %d %q, expected %d %q", scenario.target, status, body, scenario.status, scenario.body)
		}
	}
	status, _, headers = request("OPTIONS", "/api/sessions", server.URL)
	if status != 204 || headers.Get("Access-Control-Allow-Origin") != server.URL {
		t.Fatalf("same-origin preflight: %d %v", status, headers)
	}
	duplicate, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/sessions", nil)
	if err != nil {
		t.Fatal(err)
	}
	duplicate.Header["Origin"] = []string{server.URL, "https://foreign.example"}
	response, err := server.Client().Do(duplicate)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != 403 || string(body) != "Forbidden origin" || response.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("duplicate origins bypassed existing denial: %d %q, %v", response.StatusCode, body, err)
	}
}
