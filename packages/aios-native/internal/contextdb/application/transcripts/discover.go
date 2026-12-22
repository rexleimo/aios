package transcripts

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/klauspost/compress/zstd"
)

var claudeSlugUnsafe = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// Discover finds default local transcript sources for the four supported
// clients, restricted to the current workspace unless workspaceRoot is empty.
func Discover(workspaceRoot string, opts Options) []SourceSpec {
	home := opts.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	env := opts.Env
	variants := workspaceVariants(workspaceRoot)
	var out []SourceSpec
	// Claude Code project transcripts.
	claudeRoot := envLookup(env, "CLAUDE_CONFIG_DIR")
	if claudeRoot == "" {
		claudeRoot = filepath.Join(home, ".claude")
	}
	projectsRoot := filepath.Join(claudeRoot, "projects")
	if len(variants) == 0 {
		out = append(out, findFiles("claude", projectsRoot, []string{".jsonl"})...)
	} else if entries, err := os.ReadDir(projectsRoot); err == nil {
		slugs := claudeSlugs(variants)
		for _, entry := range entries {
			if !entry.IsDir() || !slugs[strings.ToLower(entry.Name())] {
				continue
			}
			out = append(out, findFiles("claude", filepath.Join(projectsRoot, entry.Name()), []string{".jsonl"})...)
		}
	}
	// Codex session rollouts (plain and zstd-compressed).
	codexRoot := envLookup(env, "CODEX_HOME")
	if codexRoot == "" {
		codexRoot = filepath.Join(home, ".codex")
	}
	codexDirs := []string{filepath.Join(codexRoot, "sessions"), filepath.Join(codexRoot, "archived_sessions")}
	if extra := envLookup(env, "AIOS_CODEX_SESSIONS_DIR"); extra != "" && extra != codexRoot {
		codexDirs = append(codexDirs, filepath.Join(extra, "sessions"), filepath.Join(extra, "archived_sessions"))
	}
	for _, dir := range codexDirs {
		for _, spec := range findFiles("codex", dir, []string{".jsonl", ".jsonl.zst"}) {
			if len(variants) == 0 || codexMatchesWorkspace(spec.Path, variants) {
				out = append(out, spec)
			}
		}
	}
	// Gemini CLI chats.
	geminiRoot := envLookup(env, "GEMINI_CONFIG_DIR")
	if geminiRoot == "" {
		geminiRoot = filepath.Join(home, ".gemini")
	}
	tmp := filepath.Join(geminiRoot, "tmp")
	if entries, err := os.ReadDir(tmp); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(tmp, entry.Name())
			if len(variants) > 0 && !geminiMatchesWorkspace(dir, variants) {
				continue
			}
			out = append(out, findFiles("gemini", filepath.Join(dir, "chats"), []string{".jsonl"})...)
		}
	}
	// OpenCode SQLite database (read-only; rows filter by session directory in sync).
	db := envLookup(env, "AIOS_OPENCODE_DB")
	if db == "" {
		dataHome := envLookup(env, "XDG_DATA_HOME")
		if dataHome == "" {
			dataHome = filepath.Join(home, ".local", "share")
		}
		db = filepath.Join(dataHome, "opencode", "opencode.db")
	}
	if info, err := os.Stat(db); err == nil && !info.IsDir() {
		out = append(out, SourceSpec{Client: "opencode", Path: db})
	}
	return out
}

func findFiles(client, root string, suffixes []string) []SourceSpec {
	var out []SourceSpec
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		lower := strings.ToLower(entry.Name())
		for _, suffix := range suffixes {
			if strings.HasSuffix(lower, suffix) {
				out = append(out, SourceSpec{Client: client, Path: path})
				break
			}
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func cleanPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if abs, err := filepath.Abs(value); err == nil {
		value = abs
	}
	return filepath.Clean(value)
}

func slashPath(value string) string {
	return strings.TrimRight(filepath.ToSlash(value), "/")
}

func pathsEqual(a, b string) bool {
	left, right := slashPath(cleanPath(a)), slashPath(cleanPath(b))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func workspaceVariants(root string) []string {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	out := []string{}
	add := func(value string) {
		cleaned := cleanPath(value)
		if cleaned == "" {
			return
		}
		for _, existing := range out {
			if pathsEqual(existing, cleaned) {
				return
			}
		}
		out = append(out, cleaned)
	}
	add(root)
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		add(resolved)
	}
	return out
}

func claudeSlugs(variants []string) map[string]bool {
	out := map[string]bool{}
	for _, variant := range variants {
		for _, candidate := range []string{variant, filepath.ToSlash(variant), filepath.FromSlash(variant)} {
			out[strings.ToLower(claudeSlugUnsafe.ReplaceAllString(candidate, "-"))] = true
		}
	}
	return out
}

func codexMatchesWorkspace(path string, variants []string) bool {
	cwd, roots, ok := readCodexMeta(path)
	if !ok {
		return false
	}
	candidates := append([]string{cwd}, roots...)
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		for _, variant := range variants {
			if pathsEqual(candidate, variant) {
				return true
			}
		}
	}
	return false
}

func readCodexMeta(path string) (string, []string, bool) {
	file, err := os.Open(path)
	if err != nil {
		return "", nil, false
	}
	defer file.Close()
	var reader io.Reader = file
	if strings.HasSuffix(strings.ToLower(path), ".zst") {
		decoder, err := zstd.NewReader(file, zstd.WithDecoderConcurrency(1))
		if err != nil {
			return "", nil, false
		}
		defer decoder.Close()
		reader = decoder
	}
	stream := bufio.NewReaderSize(reader, 64*1024)
	for i := 0; i < 8; i++ {
		line, _, _, tooLarge, readErr := readLineLimited(stream, 4*1024*1024)
		if readErr != nil && len(line) == 0 {
			return "", nil, false
		}
		if len(line) == 0 {
			return "", nil, false
		}
		if tooLarge {
			return "", nil, false
		}
		var obj map[string]any
		if json.Unmarshal(line, &obj) != nil {
			return "", nil, false
		}
		if strings.TrimSpace(stringField(obj, "type")) == "session_meta" {
			payload, _ := obj["payload"].(map[string]any)
			cwd := strings.TrimSpace(stringField(payload, "cwd"))
			roots := []string{}
			if values, ok := payload["runtime_workspace_roots"].([]any); ok {
				for _, item := range values {
					if root, ok := item.(string); ok && strings.TrimSpace(root) != "" {
						roots = append(roots, strings.TrimSpace(root))
					}
				}
			}
			return cwd, roots, true
		}
	}
	return "", nil, false
}

func geminiMatchesWorkspace(dir string, variants []string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, ".project_root"))
	if err == nil {
		marker := strings.TrimSpace(string(raw))
		if marker == "" {
			return false
		}
		for _, variant := range variants {
			if pathsEqual(marker, variant) {
				return true
			}
		}
		return false
	}
	if len(variants) == 0 {
		return false
	}
	base := filepath.Base(variants[0])
	return strings.EqualFold(filepath.Base(dir), base)
}
