package configuration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	composition "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/tests/configuration/browser"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func readBytes(t *testing.T, file string) []byte {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func putBytes(t *testing.T, file string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(file, raw, 0644); err != nil {
		t.Fatal(err)
	}
}
func noTemps(t *testing.T, root string) {
	t.Helper()
	for file := range tree(t, root) {
		if strings.HasSuffix(file, ".tmp") {
			t.Fatal("owned temp not removed", file)
		}
	}
}
func TestCheckedWriterRealFilesystem(t *testing.T) {
	for _, scenario := range []string{"commit", "stale-foreign", "revision-false", "revision-error", "backup-failure", "rename-failure", "cancelled", "missing-create", "missing-foreign-created"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "config.json")
			original := []byte("{ \"foreign\": \"😀\" }\r\n")
			if !strings.HasPrefix(scenario, "missing-") {
				putBytes(t, file, original)
			}
			store := filesystem.ConfigurationStore{}
			snapshot, err := store.Snapshot(context.Background(), file)
			if err != nil {
				t.Fatal(err)
			}
			foreign := filepath.Join(root, "foreign.keep")
			putBytes(t, foreign, []byte("foreign-recovery-data"))
			foreignBefore := tree(t, root)["foreign.keep"]
			request := configuration.CommitRequest{Original: snapshot, Text: []byte("{\"new\": true}\n")}
			ctx := context.Background()
			revisionError := errors.New("fixture revision unavailable")
			switch scenario {
			case "stale-foreign", "missing-foreign-created":
				putBytes(t, file, []byte("foreign-later-edit"))
			case "revision-false":
				request.CheckRevision = func(context.Context) (bool, error) { return false, nil }
			case "revision-error":
				request.CheckRevision = func(context.Context) (bool, error) { return false, revisionError }
			case "backup-failure":
				request.BackupDir = foreign
			case "rename-failure":
				request.CheckRevision = func(context.Context) (bool, error) {
					if err := os.Remove(file); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(file, 0755); err != nil {
						t.Fatal(err)
					}
					putBytes(t, filepath.Join(file, "foreign.keep"), []byte("retain"))
					return true, nil
				}
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			before := tree(t, root)
			result, err := store.Commit(ctx, request)
			switch scenario {
			case "commit", "missing-create":
				if err != nil || !result.Written || !bytes.Equal(readBytes(t, file), request.Text) {
					t.Fatalf("commit failed: %+v %v", result, err)
				}
				digest := sha256.Sum256(request.Text)
				if result.CommittedFingerprint != hex.EncodeToString(digest[:]) {
					t.Fatal("wrong committed raw hash")
				}
			case "stale-foreign", "missing-foreign-created":
				if err != nil || result.Written || string(readBytes(t, file)) != "foreign-later-edit" {
					t.Fatalf("foreign state overwritten: %+v %v", result, err)
				}
			case "revision-false":
				if err != nil || result.Written || !bytes.Equal(readBytes(t, file), original) {
					t.Fatal("revision false mutated target", result, err)
				}
			case "revision-error":
				if !errors.Is(err, revisionError) || result.Written || !bytes.Equal(readBytes(t, file), original) {
					t.Fatal("revision error lost", result, err)
				}
			case "rename-failure":
				if err == nil || result.Written || string(readBytes(t, filepath.Join(file, "foreign.keep"))) != "retain" {
					t.Fatal("failed rename removed foreign data", result, err)
				}
			case "backup-failure", "cancelled":
				if err == nil || result.Written || !reflect.DeepEqual(before, tree(t, root)) {
					t.Fatal("failed preparation mutated tree", result, err)
				}
			}
			if result.BackupPath != "" && scenario != "backup-failure" {
				if !bytes.Equal(readBytes(t, result.BackupPath), original) {
					t.Fatal("recovery backup lost original bytes")
				}
				info, err := os.Stat(result.BackupPath)
				if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
					t.Fatal("backup permissions", info, err)
				}
				if runtime.GOOS == "windows" {
					t.Log("Windows mode semantics: exclusive backup created; POSIX permission bits validated on Linux")
				}
			}
			if tree(t, root)["foreign.keep"] != foreignBefore {
				t.Fatal("foreign recovery file changed")
			}
			noTemps(t, root)
		})
	}
}
func TestBrowserStructuralPortRuntime(t *testing.T) {
	var port browser.Configuration
	concrete, err := composition.NewConfigurationPort()
	if err != nil {
		t.Fatal(err)
	}
	port = concrete
	root := t.TempDir()
	file := filepath.Join(root, "config.json")
	putBytes(t, file, []byte("{\"keep\":1}\n"))
	before := tree(t, root)
	request := map[string]any{"filePath": file, "shape": map[string]any{"format": "json", "entryPath": "mcpServers", "allowedFields": nil}, "edits": []any{map[string]any{"serverName": "owned", "entry": map[string]any{"command": "inert"}}}}
	raw, err := text16.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := port.PlanServerEdits(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, tree(t, root)) {
		t.Fatal("port planning wrote state")
	}
	var envelope struct {
		Schema string
		Result struct {
			Status string
			Text   string
		}
		Snapshot struct {
			FilePath       string
			OriginalBase64 *string
		}
	}
	if err := text16.Unmarshal(plan, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Schema != "aios.configuration.plan.v1" || envelope.Result.Status != "planned" {
		t.Fatal(string(plan))
	}
	commit, _ := text16.Marshal(map[string]any{"filePath": envelope.Snapshot.FilePath, "originalBase64": envelope.Snapshot.OriginalBase64, "text": envelope.Result.Text})
	called := false
	failure := errors.New("revision callback failure")
	result, err := port.WriteCheckedWithRevision(context.Background(), commit, func(context.Context) (bool, error) { called = true; return false, failure })
	if !called || !errors.Is(err, failure) || !bytes.Equal(readBytes(t, file), []byte("{\"keep\":1}\n")) {
		t.Fatal("port lost callback or overwrote target", err)
	}
	var response struct {
		Written    bool
		BackupPath string
	}
	if err := text16.Unmarshal(result, &response); err != nil {
		t.Fatal(err)
	}
	if response.Written || response.BackupPath == "" {
		t.Fatal("port lost recovery reference", string(result))
	}
	result, err = port.WriteChecked(context.Background(), commit)
	if err != nil {
		t.Fatal(err)
	}
	if err := text16.Unmarshal(result, &response); err != nil {
		t.Fatal(err)
	}
	if !response.Written || string(readBytes(t, file)) != envelope.Result.Text {
		t.Fatal("port failed to commit", string(result))
	}
	noTemps(t, root)
}
