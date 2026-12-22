// Package transcripts projects local coding-client session logs into a
// rebuildable, git-ignored ContextDB sidecar. Source files are read-only.
package transcripts

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
)

const DefaultMaxRecordBytes = 256 * 1024

// Record is one normalized transcript message.
type Record struct {
	EventID    string             `json:"eventId"`
	Client     string             `json:"client"`
	SessionID  string             `json:"sessionId"`
	Role       string             `json:"role"`
	Text       string             `json:"text"`
	Timestamp  string             `json:"timestamp,omitempty"`
	Source     string             `json:"source"`
	Line       int                `json:"line,omitempty"`
	Redactions []safety.Redaction `json:"redactions,omitempty"`
}

// Loss records a skipped source record. Losses are explicit, never silent.
type Loss struct {
	Client   string `json:"client"`
	Source   string `json:"source"`
	Reason   string `json:"reason"`
	Line     int    `json:"line,omitempty"`
	Bytes    int    `json:"bytes,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Recorded string `json:"recordedAt"`
}

// Cursor is the durable incremental position for one source.
type Cursor struct {
	Client  string `json:"client"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`
	Offset  int64  `json:"offset"`
	Line    int    `json:"line"`
	Seq     int64  `json:"seq,omitempty"`
	Session string `json:"sessionId,omitempty"`
	Updated string `json:"updatedAt"`
}

// SourceSpec identifies an explicit local transcript source.
type SourceSpec struct {
	Client string
	Path   string
}

// Options controls discovery and parsing. Explicit Sources replace discovery.
type Options struct {
	Sources        []SourceSpec
	DerivedRoot    string
	MaxRecordBytes int
	Home           string
	Env            map[string]string
	Rebuild        bool
	Now            func() time.Time
}

// Summary reports one Sync invocation.
type Summary struct {
	Sources   int    `json:"sources"`
	Parsed    int    `json:"parsed"`
	Appended  int    `json:"appended"`
	Duplicate int    `json:"duplicates"`
	Losses    int    `json:"losses"`
	Derived   string `json:"derivedRoot"`
}

// QueryOptions filters the read-only projection.
type QueryOptions struct {
	Client    string
	SessionID string
	Query     string
	Limit     int
}

func envLookup(env map[string]string, key string) string {
	if env != nil {
		return strings.TrimSpace(env[key])
	}
	return strings.TrimSpace(os.Getenv(key))
}

// DerivedRoot returns the git-ignored projection directory for a workspace.
func DerivedRoot(workspaceRoot string) string {
	return filepath.Join(workspaceRoot, ".aios", "context-db", "transcripts")
}

func sourceKey(s SourceSpec) string {
	abs, err := filepath.Abs(s.Path)
	if err != nil {
		abs = s.Path
	}
	return s.Client + "|" + filepath.ToSlash(abs)
}

func eventID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".transcript-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func ensureIgnored(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	marker := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(marker); errors.Is(err, os.ErrNotExist) {
		return os.WriteFile(marker, []byte("*\n"), 0o644)
	}
	return nil
}

func loadCursors(path string) map[string]Cursor {
	out := map[string]Cursor{}
	raw, err := os.ReadFile(path)
	if err == nil && json.Unmarshal(raw, &out) == nil {
		return out
	}
	return map[string]Cursor{}
}

func saveCursors(path string, cursors map[string]Cursor) error {
	data, err := json.MarshalIndent(cursors, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}

func loadLosses(path string) ([]Loss, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var out []Loss
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var loss Loss
		if json.Unmarshal([]byte(line), &loss) == nil {
			out = append(out, loss)
		}
	}
	return out, scanner.Err()
}

func loadProjection(path string) ([]Record, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var out []Record
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 256*1024), 8*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var row Record
		if json.Unmarshal([]byte(line), &row) == nil {
			out = append(out, row)
		}
	}
	return out, scanner.Err()
}

func appendJSONL(path string, rows any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	switch items := rows.(type) {
	case []Record:
		for _, item := range items {
			if err := encoder.Encode(item); err != nil {
				return err
			}
		}
	case []Loss:
		for _, item := range items {
			if err := encoder.Encode(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// Query reads the projection without ever touching source transcripts.
func Query(derivedRoot string, opts QueryOptions) ([]Record, error) {
	rows, err := loadProjection(filepath.Join(derivedRoot, "projection.jsonl"))
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(opts.Query))
	out := []Record{}
	for _, row := range rows {
		if opts.Client != "" && row.Client != opts.Client {
			continue
		}
		if opts.SessionID != "" && row.SessionID != opts.SessionID {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(row.Text+" "+row.SessionID), needle) {
			continue
		}
		out = append(out, row)
		if opts.Limit > 0 && len(out) >= opts.Limit {
			break
		}
	}
	return out, nil
}

// Block renders a bounded read-only markdown view for ContextDB packet or
// handoff consumers. It never mutates the projection or touches sources.
func Block(derivedRoot string, opts QueryOptions, maxChars int) (string, error) {
	rows, err := Query(derivedRoot, opts)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", nil
	}
	lines := []string{}
	for _, row := range rows {
		text := strings.Join(strings.Fields(row.Text), " ")
		lines = append(lines, "- ["+row.Client+"/"+row.SessionID+"] "+row.Role+": "+text)
	}
	out := strings.Join(lines, "\n")
	if maxChars > 0 && len(out) > maxChars {
		cut := maxChars
		for cut > 0 && !utf8.RuneStart(out[cut]) {
			cut--
		}
		out = out[:cut]
	}
	return out, nil
}

// Losses returns all explicitly recorded skips.
func Losses(derivedRoot string) ([]Loss, error) {
	return loadLosses(filepath.Join(derivedRoot, "losses.jsonl"))
}

// Sync incrementally parses all configured sources into the projection.
func Sync(ctx context.Context, workspaceRoot string, opts Options) (Summary, error) {
	derived := opts.DerivedRoot
	if derived == "" {
		derived = DerivedRoot(workspaceRoot)
	}
	summary := Summary{Derived: derived}
	if err := ensureIgnored(derived); err != nil {
		return summary, err
	}
	if opts.Rebuild {
		for _, name := range []string{"projection.jsonl", "losses.jsonl", "cursors.json"} {
			if err := os.Remove(filepath.Join(derived, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return summary, err
			}
		}
	}
	maxBytes := opts.MaxRecordBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxRecordBytes
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	sources := opts.Sources
	if len(sources) == 0 {
		sources = Discover(workspaceRoot, opts)
	}
	sort.SliceStable(sources, func(i, j int) bool { return sourceKey(sources[i]) < sourceKey(sources[j]) })

	projectionPath := filepath.Join(derived, "projection.jsonl")
	existingRows, err := loadProjection(projectionPath)
	if err != nil {
		return summary, err
	}
	seen := map[string]bool{}
	for _, row := range existingRows {
		seen[row.EventID] = true
	}
	cursorsPath := filepath.Join(derived, "cursors.json")
	cursors := loadCursors(cursorsPath)
	cur := newCursorState(maxBytes, now)
	summary.Sources = len(sources)
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		abs, err := filepath.Abs(source.Path)
		if err != nil {
			return summary, err
		}
		key := sourceKey(source)
		prev := cursors[key]
		if prev.Client == "" {
			prev = Cursor{Client: source.Client, Source: filepath.ToSlash(abs), Kind: sourceKind(abs)}
		}
		var records []Record
		var losses []Loss
		var next Cursor
		switch {
		case strings.EqualFold(source.Client, "opencode") || strings.HasSuffix(strings.ToLower(abs), ".db"):
			records, losses, next, err = syncOpenCodeScoped(ctx, source.Client, abs, workspaceRoot, prev, maxBytes, now, openCodeBatchLimit)
		case strings.HasSuffix(strings.ToLower(abs), ".zst") || strings.HasSuffix(strings.ToLower(abs), ".jsonl.zst"):
			records, losses, next, err = syncZstdJSONL(source.Client, abs, prev, maxBytes, now)
		default:
			records, losses, next, err = syncPlainJSONL(source.Client, abs, prev, maxBytes, now)
		}
		if err != nil {
			// Missing or unreadable source is recorded, not silently ignored.
			losses = append(losses, Loss{Client: source.Client, Source: filepath.ToSlash(abs), Reason: "source_read_error", Detail: err.Error(), Recorded: now().UTC().Format(time.RFC3339)})
			next = prev
		}
		next.Updated = now().UTC().Format(time.RFC3339)
		cursors[key] = next
		summary.Parsed += len(records)
		unique := make([]Record, 0, len(records))
		for _, row := range records {
			sanitized, sanitizeErr := safety.SanitizeIngress(row.Text, safety.Options{Target: "local transcript"})
			if sanitizeErr != nil {
				lossSource := row.Source
				if lossSource == "" {
					lossSource = filepath.ToSlash(abs)
				}
				losses = append(losses, Loss{
					Client: source.Client, Source: lossSource, Reason: "unsafe_content",
					Line: row.Line, Bytes: len(row.Text), Detail: sanitizeErr.Error(),
					Recorded: now().UTC().Format(time.RFC3339),
				})
				continue
			}
			row.Text = sanitized.Text
			if len(sanitized.Redactions) > 0 {
				row.Redactions = sanitized.Redactions
			}
			if row.EventID == "" {
				row.EventID = eventID(row.Client, row.SessionID, row.Source, fmt.Sprint(row.Line), row.Role, row.Text)
			}
			if seen[row.EventID] {
				summary.Duplicate++
				continue
			}
			seen[row.EventID] = true
			unique = append(unique, row)
		}
		if len(unique) > 0 {
			if err := appendJSONL(projectionPath, unique); err != nil {
				return summary, err
			}
			summary.Appended += len(unique)
		}
		if len(losses) > 0 {
			if err := appendJSONL(filepath.Join(derived, "losses.jsonl"), losses); err != nil {
				return summary, err
			}
			summary.Losses += len(losses)
		}
		if err := saveCursors(cursorsPath, cursors); err != nil {
			return summary, err
		}
	}
	_ = cur
	if _, err := os.Stat(projectionPath); errors.Is(err, os.ErrNotExist) {
		_ = writeAtomic(projectionPath, nil)
	}
	if _, err := os.Stat(filepath.Join(derived, "losses.jsonl")); errors.Is(err, os.ErrNotExist) {
		_ = writeAtomic(filepath.Join(derived, "losses.jsonl"), nil)
	}
	return summary, nil
}

type cursorState struct {
	maxBytes int
	now      func() time.Time
}

func newCursorState(maxBytes int, now func() time.Time) *cursorState {
	return &cursorState{maxBytes: maxBytes, now: now}
}

func sourceKind(path string) string {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".zst") {
		return "jsonl.zst"
	}
	if strings.HasSuffix(lower, ".db") {
		return "sqlite"
	}
	return "jsonl"
}

func readLineLimited(reader *bufio.Reader, max int) (line []byte, consumed int64, complete bool, tooLarge bool, err error) {
	var buf []byte
	for {
		chunk, readErr := reader.ReadSlice('\n')
		consumed += int64(len(chunk))
		if !tooLarge {
			if len(buf)+len(chunk) > max+1 {
				tooLarge = true
				buf = nil
			} else {
				buf = append(buf, chunk...)
			}
		}
		if readErr == nil {
			complete = true
			break
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		return nil, consumed, false, tooLarge, readErr
	}
	if tooLarge {
		return nil, consumed, complete, true, nil
	}
	buf = bytesTrimLine(buf)
	return buf, consumed, complete, false, nil
}

func bytesTrimLine(buf []byte) []byte {
	if len(buf) > 0 && buf[len(buf)-1] == '\n' {
		buf = buf[:len(buf)-1]
	}
	if len(buf) > 0 && buf[len(buf)-1] == '\r' {
		buf = buf[:len(buf)-1]
	}
	return buf
}
