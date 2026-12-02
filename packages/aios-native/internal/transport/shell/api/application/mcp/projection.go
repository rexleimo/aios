package mcp

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var reasonPattern = regexp.MustCompile(`^[-a-z0-9:.]+$`)

func in(value string, values ...string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func safePath(value any, empty bool) (string, bool) {
	text, ok := value.(string)
	if !ok || utf8.RuneCountInString(text) > 4096 {
		return "", false
	}
	for _, character := range text {
		if character < 32 || character >= 127 && character <= 159 {
			return "", false
		}
	}
	absolute := filepath.IsAbs(text) || strings.HasPrefix(text, "/") || strings.HasPrefix(text, `\\`) || len(text) >= 3 && ((text[0] >= 'a' && text[0] <= 'z') || (text[0] >= 'A' && text[0] <= 'Z')) && text[1] == ':' && (text[2] == '/' || text[2] == '\\')
	if empty && text == "" || absolute {
		return text, true
	}
	return "", false
}

func pick(value map[string]any, keys ...string) map[string]any {
	result := map[string]any{}
	for _, key := range keys {
		if v, exists := value[key]; exists {
			result[key] = v
		}
	}
	return result
}

func project(result map[string]any) any {
	if result == nil {
		return nil
	}
	projected := pick(result, "schema", "command", "status", "exitCode")
	projected["dryRun"] = boolField(result, "dryRun")
	if reason, ok := result["reason"].(string); ok && reasonPattern.MatchString(reason) {
		projected["reason"] = reason
	}
	if cls, ok := result["classification"].(map[string]any); ok {
		if status, ok := cls["status"].(string); ok && in(status, "absent", "owned", "external", "conflict", "kept-differs") {
			projected["classification"] = map[string]any{"status": status}
		}
	}
	if truthy(result["landing"]) {
		landing, _ := result["landing"].(map[string]any)
		view := map[string]any{}
		if file, ok := safePath(landing["file"], false); ok {
			view["file"] = file
		}
		if entryPath, exists := landing["entryPath"]; exists {
			view["entryPath"] = entryPath
		}
		projected["landing"] = view
	}
	if truthy(result["planned"]) {
		planned, _ := result["planned"].(map[string]any)
		projected["planned"] = pick(planned, "bytes", "entryPath")
	}
	if backupPath, ok := safePath(result["backupPath"], true); ok {
		projected["backupPath"] = backupPath
	}
	if truthy(result["rolledBack"]) {
		rollback, _ := result["rolledBack"].(string)
		if !in(rollback, "restored-from-backup", "removed-created-file", "no-rollback-available", "rollback-incomplete") {
			rollback = "rollback-failed"
		}
		projected["rolledBack"] = rollback
	}
	recovery, recOK := result["recovery"].(map[string]any)
	rolledBack, _ := result["rolledBack"].(string)
	recReason, _ := recovery["reason"].(string)
	if rolledBack == "rollback-incomplete" && recOK && recovery != nil && in(recReason, "config-changed-after-commit", "no-rollback-available", "rollback-io-failed") {
		view := pick(recovery, "reason")
		landing, _ := result["landing"].(map[string]any)
		recCfg, _ := recovery["configPath"].(string)
		landFile, _ := landing["file"].(string)
		if recCfg == landFile {
			if cfg, ok := safePath(recovery["configPath"], false); ok {
				view["configPath"] = cfg
			}
		}
		recBP, _ := recovery["backupPath"].(string)
		resBP, _ := result["backupPath"].(string)
		if recBP == resBP {
			if bp, ok := safePath(recovery["backupPath"], true); ok {
				view["backupPath"] = bp
			}
		}
		projected["recovery"] = view
	}
	return projected
}
