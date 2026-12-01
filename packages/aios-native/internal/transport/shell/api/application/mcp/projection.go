package mcp

import (
	"path/filepath"
	"regexp"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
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
func safePath(value j.Value, empty bool) j.Value {
	if value.Kind != j.String || len(text16.Units(value.Text)) > 4096 {
		return j.Value{}
	}
	for _, character := range value.Text {
		if character < 32 || character >= 127 && character <= 159 {
			return j.Value{}
		}
	}
	text := value.Text
	absolute := filepath.IsAbs(text) || strings.HasPrefix(text, "/") || strings.HasPrefix(text, `\\`) || len(text) >= 3 && ((text[0] >= 'a' && text[0] <= 'z') || (text[0] >= 'A' && text[0] <= 'Z')) && text[1] == ':' && (text[2] == '/' || text[2] == '\\')
	if empty && text == "" || absolute {
		return value
	}
	return j.Value{}
}
func pick(value j.Value, keys ...string) j.Value {
	result := j.Obj()
	for _, key := range keys {
		result.Set(key, value.Get(key))
	}
	return result
}
func project(result j.Value) j.Value {
	if result.Kind != j.Object {
		return j.Value{Kind: j.Null}
	}
	projected := pick(result, "schema", "command", "status", "exitCode")
	projected.Set("dryRun", j.Bool(result.Get("dryRun").Bool))
	if value := result.Get("reason"); reasonPattern.MatchString(value.Text) {
		projected.Set("reason", value)
	}
	if value := result.Get("classification").Get("status"); in(value.Text, "absent", "owned", "external", "conflict", "kept-differs") {
		projected.Set("classification", j.Obj(j.Field("status", value)))
	}
	if landing := result.Get("landing"); landing.Truthy() {
		projected.Set("landing", j.Obj(j.Field("file", safePath(landing.Get("file"), false)), j.Field("entryPath", landing.Get("entryPath"))))
	}
	if planned := result.Get("planned"); planned.Truthy() {
		projected.Set("planned", pick(planned, "bytes", "entryPath"))
	}
	projected.Set("backupPath", safePath(result.Get("backupPath"), true))
	rollback := result.Get("rolledBack")
	if rollback.Truthy() {
		if !in(rollback.Text, "restored-from-backup", "removed-created-file", "no-rollback-available", "rollback-incomplete") {
			rollback = j.Str("rollback-failed")
		}
		projected.Set("rolledBack", rollback)
	}
	recovery := result.Get("recovery")
	if result.Get("rolledBack").Text == "rollback-incomplete" && recovery.Kind == j.Object && in(recovery.Get("reason").Text, "config-changed-after-commit", "no-rollback-available", "rollback-io-failed") {
		view := pick(recovery, "reason")
		if recovery.Get("configPath").Text == result.Get("landing").Get("file").Text {
			view.Set("configPath", safePath(recovery.Get("configPath"), false))
		}
		if recovery.Get("backupPath").Text == result.Get("backupPath").Text {
			view.Set("backupPath", safePath(recovery.Get("backupPath"), true))
		}
		projected.Set("recovery", view)
	}
	return projected
}
