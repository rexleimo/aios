package canonical

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
)

func normalizeRedactions(raw any) []map[string]any {
	out := []map[string]any{}
	add := func(item any) {
		row := object(item)
		kind := text(row["kind"])
		count, ok := number(row["count"])
		if kind == "" || !ok || count <= 0 {
			return
		}
		out = append(out, map[string]any{"kind": kind, "count": int(count)})
	}
	switch rows := raw.(type) {
	case []map[string]any:
		for _, row := range rows {
			add(row)
		}
	case []any:
		for _, row := range rows {
			add(row)
		}
	case []safety.Redaction:
		for _, row := range rows {
			add(map[string]any{"kind": row.Kind, "count": row.Count})
		}
	}
	return out
}

// MarkWorkspaceSeen records metadata only. Callers may ignore failures.
func (s *Store) MarkWorkspaceSeen() error {
	if trim(s.env["AIOS_NO_WORKSPACE_REGISTRY"]) == "1" {
		return nil
	}
	home := trim(s.env["AIOS_HOME"])
	if !filepath.IsAbs(home) {
		home = homeDir(s.env)
	}
	state := filepath.Join(s.WorkspaceRoot, ".aios")
	count := func(dir string, onlyDirs bool) int {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return 0
		}
		n := 0
		for _, e := range entries {
			if !onlyDirs || e.IsDir() {
				n++
			}
		}
		return n
	}
	raw, _ := readText(filepath.Join(state, "memo", "file", "events.jsonl"))
	memos := 0
	for _, line := range strings.Split(raw, "\n") {
		if trim(line) != "" {
			memos++
		}
	}
	entry := Event{"schemaVersion": 1, "path": s.WorkspaceRoot, "name": filepath.Base(s.WorkspaceRoot), "lastSeenAt": nowISO(), "aiosVersion": nil,
		"counts": Event{"sessions": count(filepath.Join(state, "context-db", "sessions"), true), "memos": memos, "plans": count(filepath.Join(state, "plans"), false)}}
	hash := sha1.Sum([]byte(s.WorkspaceRoot))
	data, _ := json.MarshalIndent(entry, "", "  ")
	return atomicText(filepath.Join(home, ".aios", "workspaces", hex.EncodeToString(hash[:])[:12]+".json"), string(data)+"\n")
}
