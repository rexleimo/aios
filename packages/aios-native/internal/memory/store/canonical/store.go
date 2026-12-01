// Package canonical owns the canonical memo files shared with the JavaScript runtime.
package canonical

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Event map[string]any

type Config struct {
	Workspace    string
	Env          map[string]string
	LockTimeout  time.Duration
	PollInterval time.Duration
}

type Store struct {
	WorkspaceRoot string
	StateRoot     string
	MemoRoot      string
	env           map[string]string
	lockTimeout   time.Duration
	pollInterval  time.Duration
}

// Error preserves the stable error codes used by the JavaScript storage API.
type Error struct {
	Code         string
	Message      string
	Path         string
	Line         int
	CurrentHash  string
	ParseMessage string
	LockPath     string
	TimeoutMs    int64
}

func (e *Error) Error() string { return e.Message }

func Open(cfg Config) (*Store, error) {
	workspace := cfg.Workspace
	if workspace == "" {
		var err error
		workspace, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	workspace, err := resolvePath(workspace)
	if err != nil {
		return nil, err
	}
	env := make(map[string]string)
	if cfg.Env == nil {
		for _, item := range os.Environ() {
			if k, v, ok := strings.Cut(item, "="); ok {
				env[k] = v
			}
		}
	} else {
		for k, v := range cfg.Env {
			env[k] = v
		}
	}
	state := trim(env["AIOS_PROJECT_STATE_DIR"])
	if state == "" {
		state = filepath.Join(workspace, ".aios")
	} else {
		if state == "~" || strings.HasPrefix(state, "~/") {
			home := homeDir(env)
			if state == "~" {
				state = home
			} else {
				state = filepath.Join(home, state[2:])
			}
		}
		if !filepath.IsAbs(state) {
			state = filepath.Join(workspace, state)
		}
	}
	state, err = resolvePath(state)
	if err != nil {
		return nil, err
	}
	timeout, poll := cfg.LockTimeout, cfg.PollInterval
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	if poll <= 0 {
		poll = 20 * time.Millisecond
	}
	return &Store{workspace, state, filepath.Join(state, "memo"), env, timeout, poll}, nil
}

func (s *Store) LookupEnv(key string) string { return s.env[key] }
func (s *Store) ContextRoot(preferLegacy bool) string {
	root := filepath.Join(s.StateRoot, "context-db")
	legacy := filepath.Join(s.WorkspaceRoot, "memory", "context-db")
	if preferLegacy && files.Exists(legacy) && !files.Exists(root) {
		return legacy
	}
	return root
}

// Windows GetFullPathName (used by filepath.Abs) trims a final space. Resolve
// through a harmless child name so workspace text follows Node's lexical path
// resolution without touching the filesystem.
func resolvePath(raw string) (string, error) {
	resolved, err := filepath.Abs(filepath.Join(raw, ".aios-path-resolution"))
	if err != nil {
		return "", err
	}
	return filepath.Dir(resolved), nil
}

func homeDir(env map[string]string) string {
	for _, key := range []string{"USERPROFILE", "HOME"} {
		if env[key] != "" {
			return env[key]
		}
	}
	home, _ := os.UserHomeDir()
	return home
}

type StorageConfig struct {
	Exists       bool
	Active, Path string
	Raw          []byte
	ParseError   error
}
type StoreCount struct {
	Exists             bool
	Records, Malformed int
	Path               string
}
type StorageView struct {
	Active      string
	Config      StorageConfig
	ConfigError error
	File, Split StoreCount
}

func (s *Store) ReadStorageConfig() (StorageConfig, error) {
	file := filepath.Join(s.MemoRoot, "config.json")
	config := StorageConfig{Active: "file", Path: file}
	raw, err := readText(file)
	config.Raw = []byte(raw)
	if err != nil {
		return config, err
	}
	if trim(raw) == "" {
		return config, nil
	}
	config.Exists = true
	var value any
	if err = text16.Unmarshal([]byte(raw), &value); err != nil {
		config.ParseError = err
		return config, fmt.Errorf("Invalid memo storage config at %s: %w", file, err)
	}
	fields := object(value)
	active, err := NormalizeStorage(str(firstTruthy(fields["active"], fields["storage"])))
	if err != nil {
		return config, fmt.Errorf("Invalid memo storage config at %s: %w", file, err)
	}
	config.Active = active
	return config, nil
}
func (s *Store) ActiveStorage() (string, error) {
	config, err := s.ReadStorageConfig()
	if err != nil {
		return "", err
	}
	return config.Active, nil
}

// StorageSelection projects getMemoStorageStatus.active. Status tolerates bad
// config and JSON syntax, but canonical normalization of either store may fail.
func (s *Store) StorageSelection(ctx context.Context) (string, error) {
	view, err := s.StorageView(ctx)
	return view.Active, err
}
func (s *Store) StorageView(ctx context.Context) (StorageView, error) {
	view := StorageView{Active: "file"}
	if err := ctx.Err(); err != nil {
		return view, err
	}
	view.Config, view.ConfigError = s.ReadStorageConfig()
	if view.ConfigError == nil {
		view.Active = view.Config.Active
	} else {
		_, err := os.Stat(view.Config.Path)
		view.Config.Exists = err == nil
	}
	_, fileErr := os.Stat(filepath.Join(s.MemoRoot, "file", "events.jsonl"))
	_, splitErr := os.Stat(filepath.Join(s.MemoRoot, "split", "events"))
	for i, backend := range []string{"file", "split"} {
		rows, err := s.ReadEvents(ctx, ReadOptions{Storage: backend, TolerateMalformed: true})
		if err != nil {
			return view, err
		}
		count := StoreCount{Records: len(rows.Events), Malformed: len(rows.Malformed), Path: rows.Path}
		if i == 0 {
			count.Exists = fileErr == nil
			view.File = count
		} else {
			count.Exists = splitErr == nil
			view.Split = count
		}
	}
	return view, nil
}
func (s *Store) ActivateStorage(ctx context.Context, target string) (string, error) {
	storage, err := NormalizeStorage(target)
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	config := struct {
		SchemaVersion int    `json:"schemaVersion"`
		Active        string `json:"active"`
		UpdatedAt     string `json:"updatedAt"`
	}{1, storage, nowISO()}
	data, err := text16.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	return storage, atomicText(filepath.Join(s.MemoRoot, "config.json"), string(data)+"\n")
}

func (s *Store) storage(raw string) (string, error) {
	if raw == "" {
		return s.ActiveStorage()
	}
	return NormalizeStorage(raw)
}

func readText(file string) (string, error) {
	return files.ReadText(file)
}

func writeText(file, content string) error {
	return files.WriteText(file, content)
}

// The temporary file lives beside its destination. os.Rename replaces existing
// files on Windows as well as Unix; no remove-before-rename gap is introduced.
func atomicText(file, content string) error {
	return files.AtomicText(file, content)
}

func uuid() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
func ISOTimeValue(millis float64) (string, error) {
	if math.IsNaN(millis) || math.IsInf(millis, 0) || math.Abs(millis) > 8640000000000000 {
		return "", &text16.ValueError{Name: "RangeError", Message: "Invalid time value"}
	}
	return formatISO(time.UnixMilli(int64(millis))), nil
}

func (s *Store) locked(ctx context.Context, task func() error) error {
	return s.lockedWithOptions(ctx, nil, task)
}

func (s *Store) lockedWithOptions(ctx context.Context, raw any, task func() error) error {
	options := files.CanonicalLockOptions(s.MemoRoot, raw, s.CanonicalLockOptions())
	return s.WithRootLock(ctx, options, task)
}

// CanonicalLockOptions retains this Store's configured lock domain and timing.
// Neighboring typed transactions use it without exporting a lock callback.
func (s *Store) CanonicalLockOptions() files.LockOptions {
	return files.CanonicalLockOptions(s.MemoRoot, nil, files.LockOptions{Timeout: s.lockTimeout, Poll: s.pollInterval})
}

func (s *Store) WithRootLock(ctx context.Context, options files.LockOptions, task func() error) error {
	err := files.WithLock(ctx, options, task)
	var locked *files.LockError
	if errors.As(err, &locked) {
		return &Error{Code: locked.Code, Path: locked.LockPath, Message: locked.Message, LockPath: locked.LockPath, TimeoutMs: locked.TimeoutMs}
	}
	return err
}

func (s *Store) ReadRaw(ctx context.Context, storage, space string, tolerate bool) (files.Raw, error) {
	resolved, err := s.storage(storage)
	if err != nil {
		return files.Raw{}, err
	}
	var raw files.Raw
	if resolved == "file" {
		raw, err = files.DefaultReader.ReadJSONL(ctx, filepath.Join(s.MemoRoot, "file", "events.jsonl"), tolerate)
	} else {
		safe := ""
		if space != "" {
			safe = SanitizeSpace(space)
		}
		raw, err = files.DefaultReader.ReadSplit(ctx, filepath.Join(s.MemoRoot, "split", "events"), safe, s.WorkspaceRoot, s.LookupEnv("AIOS_ICU_LIBRARY_DIR"), tolerate)
	}
	return raw, projectFileError(err)
}

// CreateEvent reuses the one constructor; it performs no I/O or authority grant.
func CreateEvent(storage string, fields Event) (Event, error) {
	mode := legacyEvent
	if truthy(fields["trustedProvenance"]) {
		copy := Event{}
		for k, v := range fields {
			copy[k] = v
		}
		copy["provenance"] = fields["trustedProvenance"]
		fields = copy
		mode = storedEvent
	}
	return constructEvent(storage, fields, mode)
}

func (s *Store) ConfigPath() string     { return filepath.Join(s.MemoRoot, "config.json") }
func (s *Store) FileEventsPath() string { return filepath.Join(s.MemoRoot, "file", "events.jsonl") }
func (s *Store) FilePinnedPath(safeSpace string) string {
	return filepath.Join(s.MemoRoot, "file", "pinned", safeSpace+".md")
}
func (s *Store) SplitEventsRoot() string { return filepath.Join(s.MemoRoot, "split", "events") }
func (s *Store) SplitEventDir(safeSpace string) string {
	return filepath.Join(s.SplitEventsRoot(), safeSpace)
}
func (s *Store) SplitPinnedPath(safeSpace string) string {
	return filepath.Join(s.MemoRoot, "split", "pinned", safeSpace+".md")
}
func (s *Store) DerivedDir(storage string) string {
	return filepath.Join(s.MemoRoot, "derived", storage)
}
func (s *Store) DerivedManifestPath(storage string) string {
	return filepath.Join(s.DerivedDir(storage), "manifest.json")
}
func (s *Store) DerivedDocsPath(storage string) string {
	return filepath.Join(s.DerivedDir(storage), "docs.jsonl")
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
	data, _ := text16.MarshalIndent(entry, "", "  ")
	return atomicText(filepath.Join(home, ".aios", "workspaces", hex.EncodeToString(hash[:])[:12]+".json"), string(data)+"\n")
}
