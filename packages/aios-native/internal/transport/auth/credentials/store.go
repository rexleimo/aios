// Package credentials owns the existing browser credential keys and OS boundary.
package credentials

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	Xiaohongshu = "xiaohongshu"
	Jimeng      = "jimeng"
	Password    = "password"
	Username    = "username"

	defaultServicePrefix = "aios-browser-mcp"
	fileStoreVersion     = 1
)

var Sites = []string{Xiaohongshu, Jimeng}

var (
	ErrPlatform    = errors.New("OS credential store is unavailable on this platform.")
	ErrUnavailable = errors.New("OS credential store is unavailable.")
	ErrDenied      = errors.New("Credential access denied.")
	ErrFailed      = errors.New("Credential operation failed.")
	ErrTimeout     = errors.New("Credential operation timed out.")
	ErrData        = errors.New("Credential data is unavailable.")
)

type Key struct {
	Site    string
	Account string
	Kind    string
}

// Value distinguishes a missing entry from a present, empty entry.
type Value struct {
	Text    string
	Present bool
}

// Store never discovers a new credential authority. Read follows Python strip.
type Store interface {
	Exists(context.Context, Key) (bool, error)
	Read(context.Context, Key) (Value, error)
	Replace(context.Context, Key, string) error
	Delete(context.Context, Key) (bool, error)
}

type keyLister interface {
	List(context.Context) ([]Key, error)
}

func Supported(site string) bool { return site == Xiaohongshu || site == Jimeng }

// SystemStore selects real platform authority without reading any credentials.
// Constructor injection, not a production environment switch, supplies test stores.
func SystemStore() Store {
	return newSystemStore()
}

type unavailable struct{}

func (unavailable) Exists(context.Context, Key) (bool, error)  { return false, ErrPlatform }
func (unavailable) Read(context.Context, Key) (Value, error)   { return Value{}, ErrPlatform }
func (unavailable) Replace(context.Context, Key, string) error { return ErrPlatform }
func (unavailable) Delete(context.Context, Key) (bool, error)  { return false, ErrPlatform }

// Message is the only public rendering of credential failures. Never concatenate
// underlying process/OS errors: they may contain values, argv or private paths.
func Message(err error) string {
	for _, known := range []error{ErrPlatform, ErrUnavailable, ErrDenied, ErrTimeout, ErrData} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return ErrFailed.Error()
}

func validateKey(key Key) error {
	if !Supported(key.Site) || (key.Kind != Password && key.Kind != Username) {
		return ErrFailed
	}
	return nil
}

func normalizePrefix(prefix string) string {
	trimmed := strings.Trim(prefix, "/")
	if trimmed == "" {
		return defaultServicePrefix
	}
	return trimmed
}

func encodeTarget(prefix string, key Key) (string, error) {
	if err := validateKey(key); err != nil {
		return "", err
	}
	return normalizePrefix(prefix) + "/" + key.Site + "/" + key.Kind + ":" + key.Account, nil
}

func decodeTarget(prefix, target string) (Key, bool) {
	head := normalizePrefix(prefix) + "/"
	if !strings.HasPrefix(target, head) {
		return Key{}, false
	}
	rest := target[len(head):]
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return Key{}, false
	}
	site := rest[:slash]
	afterSite := rest[slash+1:]
	colon := strings.IndexByte(afterSite, ':')
	if colon <= 0 {
		return Key{}, false
	}
	kind := afterSite[:colon]
	account := afterSite[colon+1:]
	key := Key{Site: site, Account: account, Kind: kind}
	if err := validateKey(key); err != nil {
		return Key{}, false
	}
	return key, true
}

func sortKeys(keys []Key) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Site != keys[j].Site {
			return keys[i].Site < keys[j].Site
		}
		if keys[i].Kind != keys[j].Kind {
			return keys[i].Kind < keys[j].Kind
		}
		return keys[i].Account < keys[j].Account
	})
}

type fileStorePayload struct {
	Version int               `json:"version"`
	Entries map[string]string `json:"entries"`
}

// FileStore persists credentials in a private 0600 JSON file using atomic
// write-temp-sync-rename and OS file locking. Used as the Linux system store
// and directly testable across platforms via constructor injection.
type FileStore struct {
	mu     sync.Mutex
	path   string
	prefix string
}

func NewFileStore(path string) *FileStore {
	return NewFileStoreWithPrefix(path, defaultServicePrefix)
}

func NewFileStoreWithPrefix(path, prefix string) *FileStore {
	return &FileStore{path: path, prefix: normalizePrefix(prefix)}
}

func (s *FileStore) Exists(ctx context.Context, key Key) (bool, error) {
	target, err := encodeTarget(s.prefix, key)
	if err != nil {
		return false, err
	}
	var exists bool
	err = s.withLock(ctx, false, func(present bool) error {
		if !present {
			return nil
		}
		payload, err := s.readPayload()
		if err != nil {
			return err
		}
		_, exists = payload.Entries[target]
		return nil
	})
	return exists, err
}

func (s *FileStore) Read(ctx context.Context, key Key) (Value, error) {
	target, err := encodeTarget(s.prefix, key)
	if err != nil {
		return Value{}, err
	}
	var value Value
	err = s.withLock(ctx, false, func(present bool) error {
		if !present {
			return nil
		}
		payload, err := s.readPayload()
		if err != nil {
			return err
		}
		text, ok := payload.Entries[target]
		if !ok {
			return nil
		}
		if !utf8.ValidString(text) {
			return ErrData
		}
		value = Value{Text: Strip(text), Present: true}
		return nil
	})
	return value, err
}

func (s *FileStore) Replace(ctx context.Context, key Key, text string) error {
	target, err := encodeTarget(s.prefix, key)
	if err != nil {
		return err
	}
	return s.withLock(ctx, true, func(present bool) error {
		payload := fileStorePayload{Version: fileStoreVersion, Entries: map[string]string{}}
		if present {
			loaded, err := s.readPayload()
			if err != nil {
				return err
			}
			payload = loaded
		}
		payload.Entries[target] = text
		return s.writePayload(payload)
	})
}

func (s *FileStore) Delete(ctx context.Context, key Key) (bool, error) {
	target, err := encodeTarget(s.prefix, key)
	if err != nil {
		return false, err
	}
	var deleted bool
	err = s.withLock(ctx, false, func(present bool) error {
		if !present {
			return nil
		}
		payload, err := s.readPayload()
		if err != nil {
			return err
		}
		if _, ok := payload.Entries[target]; !ok {
			return nil
		}
		delete(payload.Entries, target)
		deleted = true
		return s.writePayload(payload)
	})
	return deleted, err
}

func (s *FileStore) List(ctx context.Context) ([]Key, error) {
	var keys []Key
	err := s.withLock(ctx, false, func(present bool) error {
		if !present {
			return nil
		}
		payload, err := s.readPayload()
		if err != nil {
			return err
		}
		for target := range payload.Entries {
			if key, ok := decodeTarget(s.prefix, target); ok {
				keys = append(keys, key)
			}
		}
		sortKeys(keys)
		return nil
	})
	return keys, err
}

func (s *FileStore) withLock(ctx context.Context, createDir bool, fn func(present bool) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.path == "" {
		return ErrUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if createDir {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return mapFileErr(ctx, err)
		}
	} else {
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			return fn(false)
		} else if err != nil {
			return mapFileErr(ctx, err)
		}
	}
	lockFileHandle, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return mapFileErr(ctx, err)
	}
	defer lockFileHandle.Close()
	if err := lockFile(ctx, lockFileHandle); err != nil {
		return mapFileErr(ctx, err)
	}
	defer func() { _ = unlockFile(lockFileHandle) }()
	_, statErr := os.Stat(s.path)
	if errors.Is(statErr, os.ErrNotExist) {
		return mapFileErr(ctx, fn(false))
	}
	if statErr != nil {
		return mapFileErr(ctx, statErr)
	}
	return mapFileErr(ctx, fn(true))
}

func (s *FileStore) readPayload() (fileStorePayload, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return fileStorePayload{}, err
	}
	defer clear(raw)
	if len(raw) == 0 {
		return fileStorePayload{Version: fileStoreVersion, Entries: map[string]string{}}, nil
	}
	var payload fileStorePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fileStorePayload{}, ErrData
	}
	if payload.Entries == nil {
		payload.Entries = map[string]string{}
	}
	if payload.Version == 0 {
		payload.Version = fileStoreVersion
	}
	return payload, nil
}

func (s *FileStore) writePayload(payload fileStorePayload) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ErrFailed
	}
	defer clear(raw)
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".credentials-*.tmp")
	if err != nil {
		return err
	}
	tmpPath, cleanup := tmp.Name(), true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(raw)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmpPath, s.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func mapFileErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for _, known := range []error{ErrPlatform, ErrUnavailable, ErrDenied, ErrTimeout, ErrData, ErrFailed} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, os.ErrPermission) {
		return ErrDenied
	}
	return ErrFailed
}
