package galaxy

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
)

func normalizeProject(value string) string {
	value = strings.TrimSpace(value)
	if value == "__all" || strings.EqualFold(value, "all") {
		return ""
	}
	return value
}

func (h *handler) project(params url.Values) string {
	if params.Has("project") {
		return normalizeProject(params.Get("project"))
	}
	return normalizeProject(h.config.Project)
}

func parameter(params url.Values, key string, fallback float64) float64 {
	raw := strings.TrimSpace(params.Get(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value == 0 {
		return fallback
	}
	return value
}

func integer(value any) int {
	switch value := value.(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

func (h *handler) buildGraph(ctx context.Context, project string, limit float64, events bool, eventLimit float64, warning bool) (contextdb.Record, error) {
	options := contextdb.Record{"project": project, "limit": limit, "includeEvents": events, "eventsPerSession": eventLimit}
	graph, err := query.Genealogy(ctx, h.config.Data, options)
	if err != nil {
		return nil, err
	}
	summary, _ := graph["summary"].(map[string]any)
	if project == "" || integer(summary["sessions"]) != 0 {
		return graph, nil
	}
	delete(options, "project")
	graph, err = query.Genealogy(ctx, h.config.Data, options)
	if err == nil && warning {
		message := "No sessions matched project \"" + project + "\"; showing all workspace projects."
		switch warnings := graph["warnings"].(type) {
		case []string:
			graph["warnings"] = append(warnings, message)
		case []any:
			graph["warnings"] = append(warnings, message)
		default:
			graph["warnings"] = []string{message}
		}
	}
	return graph, err
}

func (h *handler) graph(response http.ResponseWriter, request *http.Request) error {
	params := request.URL.Query()
	graph, err := h.buildGraph(request.Context(), h.project(params), parameter(params, "limit", 40),
		params.Get("include-events") == "true", parameter(params, "events-per-session", 20), true)
	if err != nil {
		return err
	}
	return jsonResponse(response, graph)
}

func (h *handler) sessions(response http.ResponseWriter, request *http.Request) error {
	result := []contextdb.Record{}
	root := filepath.Join(h.config.Data.Root, "sessions")
	entries, err := os.ReadDir(root)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			meta, err := store.ReadJSON(filepath.Join(root, entry.Name(), "meta.json"))
			if err != nil || meta["sessionId"] == nil || meta["sessionId"] == "" {
				continue
			}
			row := contextdb.Record{}
			for _, key := range []string{"sessionId", "agent", "project", "goal", "status", "updatedAt"} {
				value := meta[key]
				if value == nil || value == "" || value == false || value == float64(0) {
					value = ""
					if key == "updatedAt" && meta["createdAt"] != nil {
						value = meta["createdAt"]
					}
				}
				row[key] = value
			}
			result = append(result, row)
		}
	}
	if len(result) > 1 {
		engine, err := icu.NewWithDirectory(h.config.Data.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
		if err != nil {
			return err
		}
		defer engine.Close()
		sort.SliceStable(result, func(i, j int) bool {
			left, _ := result[i]["updatedAt"].(string)
			right, _ := result[j]["updatedAt"].(string)
			return engine.Compare(right, left) < 0
		})
	}
	return jsonResponse(response, result)
}

func records(value any) []contextdb.Record {
	if typed, ok := value.([]contextdb.Record); ok {
		return typed
	}
	result := []contextdb.Record{}
	if values, ok := value.([]any); ok {
		for _, value := range values {
			if row, ok := value.(map[string]any); ok {
				result = append(result, row)
			}
		}
	}
	return result
}

func texts(value any) []string {
	if values, ok := value.([]string); ok {
		return values
	}
	result := []string{}
	if values, ok := value.([]any); ok {
		for _, value := range values {
			if text, ok := value.(string); ok {
				result = append(result, text)
			}
		}
	}
	return result
}

func (h *handler) file(response http.ResponseWriter, request *http.Request) error {
	file := request.URL.Query().Get("file")
	if file == "" {
		plain(response, http.StatusBadRequest, "Missing ?file=")
		return nil
	}
	resolved, ok := resolve(h.config.Data.WorkspaceRoot, file)
	if !ok {
		plain(response, http.StatusForbidden, "Path traversal denied")
		return nil
	}
	project := request.URL.Query().Get("project")
	if project == "" {
		project = h.config.Project
	}
	graph, err := h.buildGraph(request.Context(), normalizeProject(project), 500, true, 200, false)
	if err != nil {
		return err
	}
	allowed := false
	for _, node := range records(graph["nodes"]) {
		candidates := texts(node["refs"])
		if source, ok := node["sourcePath"].(string); ok {
			candidates = append([]string{source}, candidates...)
		}
		for _, candidate := range candidates {
			if strings.TrimSpace(candidate) == "" || filepath.IsAbs(candidate) {
				continue
			}
			path, inside := resolve(h.config.Data.WorkspaceRoot, candidate)
			if inside && path == resolved {
				allowed = true
			}
		}
	}
	if !allowed {
		plain(response, http.StatusForbidden, "File is not referenced by the graph")
		return nil
	}
	content, err := os.ReadFile(resolved)
	if errors.Is(err, os.ErrNotExist) {
		plain(response, http.StatusNotFound, "File not found")
		return nil
	} else if err != nil {
		plain(response, http.StatusInternalServerError, err.Error())
		return nil
	} else {
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err = response.Write(content)
	}
	return err
}
