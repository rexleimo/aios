package settings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

type Snapshot struct {
	Path, SourcePath string
	Raw              []byte
	Exists           bool
}
type Commit struct {
	Original                      Snapshot
	Text                          []byte
	BackupDirectory, BackupPrefix string
	Verify                        func(context.Context, []byte) error
	Revision                      func(context.Context) (bool, error)
}
type CommitResult struct {
	BackupPath, Hash, RolledBackTo     string
	RecoveryEnvelope, RollbackEnvelope []byte
}

// Documents is a local port. Surfaces owns the checked writer and lock; it is
// injected at composition, never replaced with a private format/write engine.
type Documents struct {
	Write func(context.Context, Commit) (CommitResult, error)
	Lock  func(context.Context, string, func(context.Context) error) error
}
type Host struct {
	Root         string
	Documents    Documents
	Compare      func(string, string) int
	Axes         func(context.Context) ([]string, error)
	VerifyStatus func(context.Context) error
}

func hash(raw []byte) string { digest := sha256.Sum256(raw); return hex.EncodeToString(digest[:]) }

func readSnapshot(file, seed string) (Snapshot, error) {
	raw, err := os.ReadFile(file)
	exists := err == nil
	source := file
	if os.IsNotExist(err) && seed != "" {
		source = seed
		raw, err = os.ReadFile(seed)
	}
	return Snapshot{Path: file, SourcePath: source, Raw: []byte(strings.ToValidUTF8(string(raw), "\uFFFD")), Exists: exists}, err
}

func errorPath(err error) any {
	var failure *ConfigError
	if errors.As(err, &failure) && failure.Path != "" {
		return failure.Path
	}
	return nil
}

func parseJSONDocument(raw []byte) (map[string]any, error) {
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	doc, _ := parsed.(map[string]any)
	return doc, nil
}

func marshalIndented(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (h Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	file := filepath.Join(h.Root, "config/host-capabilities.json")
	respond := func(status int, kind string, err error) {
		wire.JSON(w, status, map[string]any{"error": kind, "detail": err.Error()}, false)
	}
	if h.Compare == nil {
		respond(503, "configuration-unavailable", fmt.Errorf("canonical locale comparison owner unavailable"))
		return
	}
	if r.Method == "GET" {
		current, err := readSnapshot(file, "")
		if err != nil {
			respond(423, "config-unreadable", err)
			return
		}
		document, err := parseJSONDocument(current.Raw)
		if err != nil {
			respond(422, "config-invalid", fmt.Errorf("not valid JSON: %w", err))
			return
		}
		wire.JSON(w, 200, map[string]any{"path": "config/host-capabilities.json", "hash": hash(current.Raw), "editable": hostEditable(document, h.Compare)}, false)
		return
	}
	body, err := wire.ReadObject(r, 0)
	if err != nil {
		wire.JSON(w, 400, map[string]any{"error": "invalid-body"}, false)
		return
	}
	expectedHash, hashOK := body["expectedHash"].(string)
	editable, editOK := body["editable"].([]any)
	if !hashOK || !editOK {
		wire.JSON(w, 400, map[string]any{"error": "invalid-body", "detail": "expectedHash and editable are required"}, false)
		return
	}
	current, err := readSnapshot(file, "")
	if err != nil {
		respond(423, "config-unreadable", err)
		return
	}
	if hash(current.Raw) != expectedHash {
		wire.JSON(w, 409, map[string]any{"error": "stale-hash", "detail": "the file changed since it was read; reload before saving"}, false)
		return
	}
	document, err := parseJSONDocument(current.Raw)
	if err != nil {
		respond(500, "config-invalid", err)
		return
	}
	next, err := applyHost(document, editable)
	if err == nil {
		axes := []string{}
		if h.Axes != nil {
			axes, _ = h.Axes(r.Context())
		}
		err = validateHost(next, axes)
	}
	if err != nil {
		wire.JSON(w, 422, map[string]any{"error": "invalid-document", "detail": err.Error(), "path": errorPath(err)}, false)
		return
	}
	changes := hostDiff(hostEditable(document, h.Compare), hostEditable(next, h.Compare))
	if len(changes) == 0 {
		wire.JSON(w, 200, map[string]any{"ok": true, "changed": changes, "backup": nil}, false)
		return
	}
	if h.Documents.Write == nil || h.VerifyStatus == nil {
		respond(503, "configuration-unavailable", fmt.Errorf("canonical configuration writer/status owner unavailable"))
		return
	}
	raw, err := marshalIndented(next)
	if err != nil {
		respond(500, "config-write-failed", err)
		return
	}
	saved, err := h.Documents.Write(r.Context(), Commit{Original: current, Text: raw, BackupDirectory: filepath.Join(h.Root, ".aios/config-backups"), BackupPrefix: "host-capabilities", Verify: func(ctx context.Context, _ []byte) error { return h.VerifyStatus(ctx) }})
	if err != nil {
		if saved.RolledBackTo != "" {
			wire.JSON(w, 500, map[string]any{"error": "verification-failed", "detail": err.Error(), "rolledBackTo": relative(h.Root, saved.RolledBackTo)}, false)
		} else {
			respond(500, "config-write-failed", err)
		}
		return
	}
	wire.JSON(w, 200, map[string]any{"ok": true, "changed": changes, "backup": relative(h.Root, saved.BackupPath), "hash": hash(raw)}, false)
}

func relative(root, file string) string {
	if file == "" {
		return ""
	}
	value, err := filepath.Rel(root, file)
	if err != nil {
		return file
	}
	return filepath.ToSlash(value)
}
