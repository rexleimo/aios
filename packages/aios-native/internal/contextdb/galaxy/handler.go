package galaxy

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func inside(base, target string) bool {
	relative, err := filepath.Rel(base, target)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func resolve(base, target string) (string, bool) {
	if !filepath.IsAbs(target) {
		target = filepath.Join(base, target)
	}
	absolute, err := filepath.Abs(target)
	return absolute, err == nil && inside(base, absolute)
}

func originAllowed(request *http.Request) bool {
	// Node combines repeated Origin fields before validating the origin. Retain
	// that denial instead of trusting only Go Header.Get's first field value.
	raw := strings.Join(request.Header.Values("Origin"), ", ")
	if strings.TrimSpace(raw) == "" {
		return true
	}
	origin, err := url.Parse(raw)
	if err != nil || origin.Hostname() == "" {
		return false
	}
	scheme := strings.ToLower(origin.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	port := origin.Port()
	if port == "" {
		port = "80"
		if scheme == "https" {
			port = "443"
		}
	}
	hostname := strings.ToLower(origin.Hostname())
	if strings.Contains(hostname, ":") {
		hostname = "[" + hostname + "]"
	}
	return strings.ToLower(request.Host) == hostname+":"+port
}

func plain(response http.ResponseWriter, status int, value string) {
	response.Header()["Content-Type"] = nil
	response.WriteHeader(status)
	_, _ = response.Write([]byte(value))
}

func jsonResponse(response http.ResponseWriter, value any) error {
	data, err := text16.Marshal(value)
	if err != nil {
		return err
	}
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(http.StatusOK)
	_, err = response.Write(data)
	return err
}

func (h *handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	allowed := originAllowed(request)
	if allowed && request.Header.Get("Origin") != "" {
		response.Header().Set("Access-Control-Allow-Origin", request.Header.Get("Origin"))
	}
	response.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	response.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	if !allowed {
		plain(response, http.StatusForbidden, "Forbidden origin")
		return
	}
	if request.Method == http.MethodOptions {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.route(response, request); err != nil {
		response.Header().Set("Content-Type", "text/plain")
		response.WriteHeader(http.StatusInternalServerError)
		_, _ = fmt.Fprint(response, err.Error())
	}
}

func (h *handler) route(response http.ResponseWriter, request *http.Request) error {
	pathname := request.URL.EscapedPath()
	if pathname == "/" || pathname == "/index.html" {
		html, err := os.ReadFile(h.guiHTML)
		if err != nil {
			return err
		}
		config, err := text16.Marshal(map[string]string{
			"workspaceRoot": h.config.Data.WorkspaceRoot, "project": h.config.Project, "assetsRoot": h.config.AssetsRoot,
		})
		if err != nil {
			return err
		}
		injection := "<script>window.__MEMORY_GALAXY_CONFIG__=" + strings.ReplaceAll(string(config), "<", `\u003c`) + ";</script>"
		page := text16.DecodeUTF8(html)
		if strings.Contains(page, "</head>") {
			page = strings.Replace(page, "</head>", injection+"\n</head>", 1)
		} else {
			page = injection + "\n" + page
		}
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, err = response.Write([]byte(page))
		return err
	}
	if !strings.HasPrefix(pathname, "/api/") {
		file, ok := resolve(h.guiDir, "."+pathname)
		if !ok {
			plain(response, http.StatusForbidden, "Forbidden")
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			plain(response, http.StatusNotFound, "Not found")
			return nil
		}
		mime := map[string]string{".html": "text/html", ".js": "application/javascript", ".css": "text/css", ".svg": "image/svg+xml"}[filepath.Ext(file)]
		if mime == "" {
			mime = "text/plain"
		}
		response.Header().Set("Content-Type", mime+"; charset=utf-8")
		_, err = response.Write(data)
		return err
	}
	if pathname != "/api/genealogy" && pathname != "/api/sessions" && pathname != "/api/file" {
		plain(response, http.StatusNotFound, "Not found")
		return nil
	}
	workspace := h.config.Data.WorkspaceRoot
	if target := request.URL.Query().Get("workspace"); target != "" {
		absolute, err := filepath.Abs(target)
		if err != nil || absolute != workspace {
			plain(response, http.StatusForbidden, "Workspace not allowed")
			return nil
		}
	}
	switch pathname {
	case "/api/genealogy":
		return h.graph(response, request)
	case "/api/sessions":
		return h.sessions(response, request)
	case "/api/file":
		return h.file(response, request)
	default:
		plain(response, http.StatusNotFound, "Not found")
		return nil
	}
}
