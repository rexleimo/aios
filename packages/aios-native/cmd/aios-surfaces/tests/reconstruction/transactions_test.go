package reconstruction_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/mcp"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type frozenCase struct {
	ID      string `json:"id"`
	Arrange struct {
		Files []struct {
			Path  string
			State struct{ Kind, Base64 string }
		}
		ExternalEditAtBarrier    string
		AfterPreviewAppendConfig string
		Desired                  *v.Value
	}
	Expect struct {
		JSON                                                                            map[string]json.RawMessage
		RecoveryReason, ConfigBytes, BackupBytes, Ledger, LedgerBytes, AfterRemoveBytes string
		LedgerRootKeysCreated                                                           []string
		WaitDeadlineMs                                                                  int
		GeminiUnverified, HermesUnverified                                              []string
		Status, Reason                                                                  string
	}
}

func frozen(t *testing.T, id string) frozenCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/frozen-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct{ Cases []json.RawMessage }
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	for _, rawRow := range corpus.Cases {
		var identity struct{ ID string }
		if err := json.Unmarshal(rawRow, &identity); err != nil {
			t.Fatal(err)
		}
		if identity.ID == id {
			var row frozenCase
			if err := json.Unmarshal(rawRow, &row); err != nil {
				t.Fatal(err)
			}
			return row
		}
	}
	t.Fatalf("Missing frozen ID %s", id)
	return frozenCase{}
}
func setupEngine(t *testing.T, row frozenCase) (*mcp.Engine, mcp.Request, string) {
	t.Helper()
	box := t.TempDir()
	for _, file := range row.Arrange.Files {
		if file.State.Kind != "file" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(file.State.Base64)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(box, file.Path)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	files := filesystem.TransactionStore{TempRoot: box}
	owner, err := entry.NewConfigurationWithStore(files)
	if err != nil {
		t.Fatal(err)
	}
	return &mcp.Engine{Documents: owner, Files: files}, mcp.Request{Action: "add", Client: "claude", Scope: "home", Name: "owned", File: filepath.Join(box, "config.json"), LedgerDir: filepath.Join(box, "ledger"), Entry: v.NewObject(v.Field("command", v.NewString("inert")))}, box
}
func mustRead(t *testing.T, file string) []byte {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func expectFrozenJSON(t *testing.T, result *v.Value, wanted map[string]json.RawMessage) {
	t.Helper()
	for key, raw := range wanted {
		expected, err := v.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !v.Equal(result.Get(key), expected) {
			actual, _ := result.Encode("", false)
			t.Fatalf("Frozen %s expected %s; actual %s", key, raw, actual)
		}
	}
}

func TestOriginalMCPTransactions8(t *testing.T) {
	for _, id := range []string{"MCP-CONDITIONAL-COMPENSATION", "MCP-UNCHANGED-COMPENSATION"} {
		t.Run(id, func(t *testing.T) {
			row := frozen(t, id)
			engine, request, _ := setupEngine(t, row)
			engine.BeforeLedgerWrite = func(ctx context.Context, file string) error {
				if row.Arrange.ExternalEditAtBarrier != "" {
					if err := os.WriteFile(request.File, []byte(row.Arrange.ExternalEditAtBarrier), 0600); err != nil {
						t.Fatal(err)
					}
				}
				return &os.PathError{Op: "write", Path: file, Err: os.ErrPermission}
			}
			result := engine.Apply(context.Background(), request)
			expectFrozenJSON(t, result, row.Expect.JSON)
			if actual := string(mustRead(t, request.File)); actual != row.Expect.ConfigBytes {
				t.Fatalf("Frozen config bytes changed: %q", actual)
			}
			if row.Expect.RecoveryReason != "" && result.Get("recovery").Get("reason").Text != row.Expect.RecoveryReason {
				t.Fatal("Wrong recovery reason")
			}
			if row.Expect.BackupBytes != "" {
				if actual := string(mustRead(t, result.Get("backupPath").Text)); actual != row.Expect.BackupBytes {
					t.Fatalf("Backup differs: %q", actual)
				}
			}
			if _, err := os.Stat(filepath.Join(request.LedgerDir, "claude.json")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("Failed ledger must remain absent")
			}
		})
	}
	t.Run("MCP-RAW-REVISION", func(t *testing.T) {
		row := frozen(t, "MCP-RAW-REVISION")
		engine, request, _ := setupEngine(t, row)
		request.DryRun = true
		preview := engine.Apply(context.Background(), request)
		request.ExpectedRevision = preview.Get("revision").CoerceString()
		request.DryRun = false
		raw := mustRead(t, request.File)
		if err := os.WriteFile(request.File, append(raw, []byte(row.Arrange.AfterPreviewAppendConfig)...), 0600); err != nil {
			t.Fatal(err)
		}
		result := engine.Apply(context.Background(), request)
		expectFrozenJSON(t, result, row.Expect.JSON)
		if string(mustRead(t, request.File)) != row.Expect.ConfigBytes || string(mustRead(t, filepath.Join(request.LedgerDir, "claude.json"))) != row.Expect.LedgerBytes {
			t.Fatal("Stale preview wrote durable state")
		}
	})
	t.Run("MCP-NO-LOCK-STEAL", func(t *testing.T) {
		row := frozen(t, "MCP-NO-LOCK-STEAL")
		engine, request, box := setupEngine(t, row)
		sum := sha256.Sum256([]byte(request.File))
		lock := filepath.Join(box, "aios-mcp-"+hex.EncodeToString(sum[:])+".lock")
		foreign := []byte("foreign-owner-no-age-reclaim")
		if err := os.WriteFile(lock, foreign, 0600); err != nil {
			t.Fatal(err)
		}
		past := time.Now().Add(-999999 * time.Millisecond)
		if err := os.Chtimes(lock, past, past); err != nil {
			t.Fatal(err)
		}
		beforeConfig := mustRead(t, request.File)
		beforeLedger := mustRead(t, filepath.Join(request.LedgerDir, "claude.json"))
		started := time.Now()
		result := engine.Apply(context.Background(), request)
		elapsed := time.Since(started)
		expectFrozenJSON(t, result, row.Expect.JSON)
		if elapsed < time.Duration(row.Expect.WaitDeadlineMs)*time.Millisecond {
			t.Fatal("Lock deadline shortened")
		}
		if !bytes.Equal(mustRead(t, lock), foreign) || !bytes.Equal(mustRead(t, request.File), beforeConfig) || !bytes.Equal(mustRead(t, filepath.Join(request.LedgerDir, "claude.json")), beforeLedger) {
			t.Fatal("Foreign lock or fixture changed")
		}
	})
	t.Run("MCP-OPENCODE-ROOT-PROVENANCE", func(t *testing.T) {
		row := frozen(t, "MCP-OPENCODE-ROOT-PROVENANCE")
		engine, request, box := setupEngine(t, row)
		request.Client = "opencode"
		request.File = filepath.Join(box, "opencode.json")
		request.Entry = row.Arrange.Desired
		added := engine.Apply(context.Background(), request)
		if added.Get("status").Text != "installed" {
			raw, _ := added.Encode("", false)
			t.Fatal(string(raw))
		}
		var config struct {
			Experimental struct {
				Timeout int `json:"mcp_timeout"`
			}
		}
		if err := json.Unmarshal(mustRead(t, request.File), &config); err != nil {
			t.Fatal(err)
		}
		if config.Experimental.Timeout != 90000 {
			t.Fatal("Missing canonical default")
		}
		ledger := mcp.DecodeLedger("opencode", c.Snapshot{Path: filepath.Join(request.LedgerDir, "opencode.json"), Exists: true, Raw: mustRead(t, filepath.Join(request.LedgerDir, "opencode.json"))})
		record := ledger.Entries.Get("home/owned")
		var keys []string
		for _, item := range record.Get("rootKeysCreated").Items {
			keys = append(keys, item.Text)
		}
		if !reflect.DeepEqual(keys, row.Expect.LedgerRootKeysCreated) {
			t.Fatalf("Provenance: %v", keys)
		}
		request.Action = "remove"
		removed := engine.Apply(context.Background(), request)
		if removed.Get("status").Text != "uninstalled" || string(mustRead(t, request.File)) != row.Expect.AfterRemoveBytes {
			t.Fatalf("Owned root keys not removed exactly: %q", mustRead(t, request.File))
		}
		user := []byte("{\"foreign\":1,\"experimental\":{\"mcp_timeout\":12345}}\n")
		if err := os.WriteFile(request.File, user, 0600); err != nil {
			t.Fatal(err)
		}
		request.Action = "add"
		engine.Apply(context.Background(), request)
		request.Action = "remove"
		engine.Apply(context.Background(), request)
		if !bytes.Equal(mustRead(t, request.File), user) {
			t.Fatal("Deleted preexisting user timeout")
		}
	})
	t.Run("MCP-UNVERIFIED-FIELDS", func(t *testing.T) {
		row := frozen(t, "MCP-UNVERIFIED-FIELDS")
		owner, err := entry.NewConfiguration()
		if err != nil {
			t.Fatal(err)
		}
		gemini, err := owner.Catalog.Resolve("gemini", "project", nil)
		if err != nil {
			t.Fatal(err)
		}
		hermes, err := owner.Catalog.Resolve("hermes", "home", nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gemini.UnverifiedFields, row.Expect.GeminiUnverified) || !reflect.DeepEqual(hermes.UnverifiedFields, row.Expect.HermesUnverified) {
			t.Fatal("Unverified vendor fields lost")
		}
		if _, err := owner.Catalog.Resolve("unknown", "home", nil); err == nil {
			t.Fatal("Unknown schema fallback")
		}
	})
	t.Run("MCP-PI-BROWSER-PRECONDITION", func(t *testing.T) {
		row := frozen(t, "MCP-PI-BROWSER-PRECONDITION")
		engine, request, box := setupEngine(t, row)
		request.Client = "pi"
		request.Name = "mcp-browser-use"
		request.BrowserRuntime = false
		result := engine.Apply(context.Background(), request)
		if result.Get("status").Text != row.Expect.Status || result.Get("reason").Text != row.Expect.Reason {
			t.Fatal("Browser precondition bypass")
		}
		entries, err := os.ReadDir(box)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("Denied mutation created files: %v", entries)
		}
	})
	t.Run("MCP-VALUE-VECTORS", func(t *testing.T) {
		_ = frozen(t, "MCP-VALUE-VECTORS")
		entry, err := v.Parse([]byte(`{"2":"two","10":"ten","lifecycle":"lazy","command":"inert","args":["x","y"]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := mcp.Fingerprint(entry); got != "f90d34b81fbd337d94f8c90434481e014e5e0230c94d26c65e86a0f85cd1da8c" {
			t.Fatal(got)
		}
		original := mcp.Fingerprint(entry)
		entry.Set("missing", &v.Value{Kind: v.Undefined})
		if mcp.Fingerprint(entry) != original {
			t.Fatal("Undefined material")
		}
		entry.Set("missing", &v.Value{Kind: v.Null})
		if mcp.Fingerprint(entry) == original {
			t.Fatal("Null omitted")
		}
		entry.Delete("missing")
		entry.Set("args", v.NewArray(v.NewString("y"), v.NewString("x")))
		if mcp.Fingerprint(entry) == original {
			t.Fatal("Array order lost")
		}
		if len(text16.Units("A😀éZ")) != 6 {
			t.Fatal("UTF16 units lost")
		}
		sum := sha256.Sum256([]byte("abc"))
		if hex.EncodeToString(sum[:]) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
			t.Fatal("Known SHA256 vector")
		}
		if strings.TrimSpace(text16.FromUnits([]uint16{55357})) == "" {
			t.Fatal("Lone UTF16 surrogate lost")
		}
	})
}
