package reconstruction_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/tests/oracle"
)

func jsonRequest(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func response(t *testing.T, raw []byte) *v.Value {
	t.Helper()
	if len(raw) == 0 {
		t.Fatal("Lost response bytes")
	}
	value, err := v.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
func registryFixture(t *testing.T) (*entry.ConfigurationPort, string, string, []byte) {
	t.Helper()
	root := t.TempDir()
	file := filepath.Join(root, "memory", "specs", "model-registry.json")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{\"models\":[]}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	port, err := entry.NewConfigurationPort()
	if err != nil {
		t.Fatal(err)
	}
	request := jsonRequest(t, map[string]any{"rootDir": root, "registryPath": file, "expectedRevision": nil})
	return port, root, file, request
}
func deleteRequest(t *testing.T, file string, raw []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(raw)
	return jsonRequest(t, map[string]any{"filePath": file, "committedBase64": base64.StdEncoding.EncodeToString(raw), "committedFingerprint": hex.EncodeToString(sum[:]), "backupDir": nil})
}
func protocolCode(t *testing.T, raw []byte, err error, wanted string) {
	t.Helper()
	var typed *c.ProtocolError
	if !errors.As(err, &typed) || typed.Code != wanted || response(t, raw).Get("error").Get("code").CoerceString() != wanted {
		t.Fatalf("Expected %s; %s %v", wanted, raw, err)
	}
}

func TestBrowserRegistryAndDeletion(t *testing.T) {
	t.Run("live-nested-and-released-context", func(t *testing.T) {
		port, root, _, request := registryFixture(t)
		var retained context.Context
		target := filepath.Join(root, "created.json")
		committed := []byte("{}\n")
		raw, err := port.WithRegistryWriter(context.Background(), request, func(ctx context.Context) error {
			retained = ctx
			nested, nestedErr := port.WithRegistryWriter(ctx, request, func(context.Context) error { return nil })
			if nestedErr != nil || !response(t, nested).Get("nested").Bool || response(t, nested).Get("released").Bool {
				t.Fatalf("Nested exclusion: %s %v", nested, nestedErr)
			}
			write, writeErr := port.WriteChecked(ctx, jsonRequest(t, map[string]any{"filePath": target, "originalBase64": nil, "text": string(committed), "backupDir": ""}))
			if writeErr != nil || !response(t, write).Get("written").Bool {
				t.Fatalf("Checked write: %s %v", write, writeErr)
			}
			deleted, deleteErr := port.DeleteChecked(ctx, deleteRequest(t, target, committed), func(checkCtx context.Context) (bool, error) {
				if checkCtx != ctx {
					t.Fatal("Live context lost")
				}
				return true, nil
			})
			if deleteErr != nil || !response(t, deleted).Get("deleted").Bool {
				t.Fatalf("Checked delete: %s %v", deleted, deleteErr)
			}
			if !bytes.Equal(mustRead(t, response(t, deleted).Get("backupPath").Text), committed) {
				t.Fatal("Backup bytes changed")
			}
			return nil
		})
		if err != nil || !response(t, raw).Get("released").Bool || !response(t, raw).Get("callbackCompleted").Bool {
			t.Fatalf("Writer: %s %v", raw, err)
		}
		expired, expiredErr := port.WithRegistryWriter(retained, request, func(context.Context) error { t.Fatal("Expired callback ran"); return nil })
		protocolCode(t, expired, expiredErr, "REGISTRY_LOCK_RELEASED")
		expired, expiredErr = port.WriteChecked(retained, jsonRequest(t, map[string]any{"filePath": target, "originalBase64": nil, "text": "foreign", "backupDir": ""}))
		if expiredErr == nil || response(t, expired).Get("written").Bool {
			t.Fatal("Released checked write admitted")
		}
		expired, expiredErr = port.DeleteChecked(retained, deleteRequest(t, target, committed), nil)
		protocolCode(t, expired, expiredErr, "REGISTRY_LOCK_RELEASED")
		if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("Expired writer created file")
		}
	})
	t.Run("stale-empty-revision", func(t *testing.T) {
		port, root, file, _ := registryFixture(t)
		request := jsonRequest(t, map[string]any{"rootDir": root, "registryPath": file, "expectedRevision": ""})
		raw, err := port.WithRegistryWriter(context.Background(), request, func(context.Context) error { t.Fatal("Stale callback ran"); return nil })
		protocolCode(t, raw, err, "REGISTRY_STALE")
		if !response(t, raw).Get("released").Bool || !response(t, raw).Get("acquired").Bool {
			t.Fatal("Stale lock not released")
		}
	})
	t.Run("callback-failure", func(t *testing.T) {
		port, _, _, request := registryFixture(t)
		sentinel := errors.New("callback-fault")
		raw, err := port.WithRegistryWriter(context.Background(), request, func(context.Context) error { return sentinel })
		if !errors.Is(err, sentinel) || !response(t, raw).Get("released").Bool || response(t, raw).Get("callbackCompleted").Bool {
			t.Fatalf("%s %v", raw, err)
		}
	})
	t.Run("cancel-releases", func(t *testing.T) {
		port, _, _, request := registryFixture(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		raw, err := port.WithRegistryWriter(ctx, request, func(context.Context) error { cancel(); return context.Canceled })
		if !errors.Is(err, context.Canceled) || !response(t, raw).Get("released").Bool {
			t.Fatalf("%s %v", raw, err)
		}
	})
	t.Run("release-error-keeps-envelope", func(t *testing.T) {
		port, _, file, request := registryFixture(t)
		lock := file + ".write-lock"
		raw, err := port.WithRegistryWriter(context.Background(), request, func(context.Context) error {
			return os.WriteFile(filepath.Join(lock, "foreign-marker"), []byte("kept"), 0600)
		})
		if err == nil || response(t, raw).Get("released").Bool || !response(t, raw).Get("callbackCompleted").Bool {
			t.Fatalf("Release failure hidden: %s %v", raw, err)
		}
		if string(mustRead(t, filepath.Join(lock, "foreign-marker"))) != "kept" {
			t.Fatal("Release recursively removed marker")
		}
		if err := os.Remove(filepath.Join(lock, "foreign-marker")); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
	})
	for _, kind := range []string{"before", "callback-foreign", "callback-stale", "callback-error", "success"} {
		t.Run("delete/"+kind, func(t *testing.T) {
			port, root, _, _ := registryFixture(t)
			file := filepath.Join(root, "new.json")
			committed := []byte("{\"owned\":true}\r\n")
			if err := os.WriteFile(file, committed, 0600); err != nil {
				t.Fatal(err)
			}
			request := deleteRequest(t, file, committed)
			foreign := []byte("foreign-later\n")
			if kind == "before" {
				if err := os.WriteFile(file, foreign, 0600); err != nil {
					t.Fatal(err)
				}
			}
			called := 0
			raw, err := port.DeleteChecked(context.Background(), request, func(context.Context) (bool, error) {
				called++
				switch kind {
				case "callback-foreign":
					return true, os.WriteFile(file, foreign, 0600)
				case "callback-stale":
					return false, nil
				case "callback-error":
					return false, errors.New("revision-fault")
				}
				return true, nil
			})
			result := response(t, raw)
			if kind == "success" {
				if err != nil || !result.Get("deleted").Bool {
					t.Fatalf("%s %v", raw, err)
				}
				if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("Still exists")
				}
			} else {
				if err == nil || result.Get("deleted").Bool {
					t.Fatalf("Bad deletion admitted: %s", raw)
				}
				wanted := committed
				if kind == "before" || kind == "callback-foreign" {
					wanted = foreign
				}
				if !bytes.Equal(mustRead(t, file), wanted) {
					t.Fatal("Foreign or committed bytes lost")
				}
			}
			if kind == "before" {
				if called != 0 {
					t.Fatal("Foreign bytes reached revision callback")
				}
			} else if called != 1 || !bytes.Equal(mustRead(t, result.Get("backupPath").Text), committed) {
				t.Fatal("Lost exact backup or revision call")
			}
		})
	}
	t.Run("original-Node-lock-blocks-Go", func(t *testing.T) {
		port, _, file, request := registryFixture(t)
		originalRoot := oracle.Materialize(t)
		node, err := exec.LookPath("node")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, node, "testdata/browser/original-registry-holder.mjs", originalRoot, file)
		input, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(stdout)
		line, readErr := reader.ReadString('\n')
		if readErr != nil || line != "ORIGINAL_LOCK_HELD\n" {
			_ = input.Close()
			_ = cmd.Wait()
			t.Fatalf("Original lock failed %q %v %s", line, readErr, stderr.String())
		}
		started := time.Now()
		raw, callErr := port.WithRegistryWriter(context.Background(), request, func(context.Context) error { t.Error("Entered original Node lock"); return nil })
		elapsed := time.Since(started)
		_, sendErr := input.Write([]byte("release\n"))
		closeErr := input.Close()
		tail, drainErr := io.ReadAll(reader)
		waitErr := cmd.Wait()
		if sendErr != nil || closeErr != nil || drainErr != nil || waitErr != nil || !strings.Contains(string(tail), "ORIGINAL_LOCK_RELEASED") {
			t.Fatalf("Original process did not join: %v %v %v %v %s", sendErr, closeErr, drainErr, waitErr, stderr.String())
		}
		protocolCode(t, raw, callErr, "REGISTRY_LOCKED")
		if elapsed < 5*time.Second {
			t.Fatal("Shortened original 5s exclusion deadline")
		}
		if _, err := os.Stat(file + ".write-lock"); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("Original owner lock leaked")
		}
		t.Logf("Actual ORIGINAL Node pid=%d exit=%d readers=drained lockWait=%s", cmd.Process.Pid, cmd.ProcessState.ExitCode(), elapsed)
	})
}

func TestOriginalBrowserFacts50(t *testing.T) {
	box := t.TempDir()
	fixture := response(t, mustRead(t, "testdata/browser/original-browser-facts-r3.json"))
	capturedBox := fixture.Get("box").Text
	if capturedBox == "" {
		t.Fatal("Original browser fixture has no captured root")
	}
	relocateBrowserFacts(fixture, capturedBox, box)
	replay, err := fixture.Encode("", false)
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Selections []struct {
			ID               string
			Input            json.RawMessage
			Targets, Skipped *v.Value
		}
		Volatile []struct {
			ID       string
			Input    json.RawMessage
			Volatile bool
		}
		Normalized []struct {
			ID    string
			Input json.RawMessage
			Entry json.RawMessage
		}
	}
	if err := json.Unmarshal(replay, &corpus); err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{"qoder-cn", "qoder-cn-invalid-env"} {
		dir := filepath.Join(box, "homes", home, ".qoder-cn")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".qoder-app-status.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	port, err := entry.NewConfigurationPort()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range corpus.Selections {
		t.Run("targets/"+row.ID, func(t *testing.T) {
			raw, err := port.ResolveTargets(context.Background(), row.Input)
			if err != nil {
				t.Fatalf("%s: %v", raw, err)
			}
			actual, err := v.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			for key, wanted := range map[string]*v.Value{"targets": row.Targets, "skipped": row.Skipped} {
				if !v.Equal(actual.Get(key), wanted) {
					expected, _ := wanted.Encode("", false)
					t.Fatalf("Original %s expected %s; got %s", key, expected, raw)
				}
			}
		})
	}
	for _, row := range corpus.Volatile {
		t.Run("volatility/"+row.ID, func(t *testing.T) {
			if row.ID == "default-env" {
				request := response(t, row.Input)
				request.Set("tmpDir", v.NewString(os.TempDir()))
				var err error
				row.Input, err = request.Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
			}
			raw, err := port.IsVolatileRoot(context.Background(), row.Input)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := v.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if actual.Get("volatile").Bool != row.Volatile {
				t.Fatalf("Original volatile=%v; got %s", row.Volatile, raw)
			}
		})
	}
	for _, row := range corpus.Normalized {
		t.Run("normalize/"+row.ID, func(t *testing.T) {
			raw, err := port.NormalizeMCPEntry(context.Background(), row.Input)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := v.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := v.Parse(row.Entry)
			if err != nil {
				t.Fatal(err)
			}
			if !v.Equal(actual.Get("entry"), expected) {
				t.Fatalf("Original expected %s; got %s", row.Entry, raw)
			}
		})
	}
}

func relocateBrowserFacts(value *v.Value, capturedRoot, root string) {
	switch value.Kind {
	case v.String:
		if value.Text == capturedRoot {
			value.Text = root
		} else if relative, ok := strings.CutPrefix(value.Text, capturedRoot+"\\"); ok {
			value.Text = filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(relative, "\\", "/")))
		}
	case v.Array:
		for _, child := range value.Items {
			relocateBrowserFacts(child, capturedRoot, root)
		}
	case v.Object:
		for _, field := range value.Members {
			relocateBrowserFacts(field.Value, capturedRoot, root)
		}
	}
}
