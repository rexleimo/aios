package composition_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
)

type originalFileFact struct {
	Kind     string
	Hash     string
	Modified time.Time
}

func originalTreeFacts(t *testing.T, root string) map[string]originalFileFact {
	t.Helper()
	facts := map[string]originalFileFact{}
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			t.Fatal("unexpected symlink", file)
		}
		if file == root {
			return nil
		}
		relative, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			facts[relative] = originalFileFact{Kind: "directory"}
			return nil
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		stat, err := entry.Info()
		if err != nil {
			return err
		}
		digest := sha256.Sum256(raw)
		facts[relative] = originalFileFact{Kind: "file", Hash: hex.EncodeToString(digest[:]), Modified: stat.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return facts
}

// Route-level cases requiring only raw filesystem/request facts are executed
// through actual native composition. Trust has a separate exact case suite.
// Cases requiring canonical owner execution are deliberately outside this
// selector; a canned owner result can never qualify them.
func TestParentOriginalHTTPFilesystemCases(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("AIOS_ORIGINAL_CASES"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != os.Getenv("AIOS_ORIGINAL_CASES_SHA256") {
		t.Fatal("original case bytes changed")
	}
	var corpus struct{ Cases []json.RawMessage }
	if err = json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	observed := 0
	for _, source := range corpus.Cases {
		var head struct {
			ID              string
			Act             struct{ Kind string }
			Arrange, Expect map[string]json.RawMessage
		}
		if err = json.Unmarshal(source, &head); err != nil {
			t.Fatal(err)
		}
		if head.Act.Kind != "actual-Go-HTTP" {
			continue
		}
		supported := true
		for key := range head.Arrange {
			if key != "token" && key != "files" {
				supported = false
			}
		}
		for key := range head.Expect {
			if key != "status" && key != "headers" && key != "body" && key != "wholeFixtureUnchanged" {
				supported = false
			}
		}
		if !supported {
			continue
		}
		observed++
		t.Run(head.ID, func(t *testing.T) {
			var c struct {
				ID      string
				Arrange struct {
					Files []struct {
						Path  string
						State struct{ Kind, Base64, SHA256 string }
					}
				}
				Act struct {
					Method, RawPath, BodyUTF8 string
					Headers                   map[string]string
				}
				Expect struct {
					Status                int
					Headers               map[string]string
					Body                  json.RawMessage
					WholeFixtureUnchanged bool
				}
			}
			if err := json.Unmarshal(source, &c); err != nil {
				t.Fatal(err)
			}
			root, home := t.TempDir(), t.TempDir()
			for _, file := range c.Arrange.Files {
				if file.State.Kind != "file" {
					t.Fatal("unsupported fixture state", file.State.Kind)
				}
				bytes, err := base64.StdEncoding.DecodeString(file.State.Base64)
				if err != nil {
					t.Fatal(err)
				}
				digest := sha256.Sum256(bytes)
				if hex.EncodeToString(digest[:]) != file.State.SHA256 {
					t.Fatal("original fixture hash", file.Path)
				}
				target := filepath.Join(root, file.Path)
				relative, err := filepath.Rel(root, target)
				if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
					t.Fatal("fixture escaped scope")
				}
				if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(target, bytes, 0600); err != nil {
					t.Fatal(err)
				}
			}
			before, beforeHome := originalTreeFacts(t, root), originalTreeFacts(t, home)
			collator, err := icu.New()
			if err != nil {
				t.Fatal(err)
			}
			defer collator.Close()
			calls := 0
			owner, err := api.Compose(api.Config{Root: root, Home: home, Env: func(string) string { return "" }, Compare: collator.Compare, Capability: capability.Port{Identity: "no-owner-result-fixture", Run: func(context.Context, capability.Request) capability.Result {
				calls++
				t.Fatal("original read/refusal unexpectedly reached process owner")
				return capability.Result{}
			}}})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(c.Act.Method, "http://127.0.0.1:3126"+c.Act.RawPath, strings.NewReader(c.Act.BodyUTF8))
			request.ContentLength = -1
			for key, value := range c.Act.Headers {
				request.Header.Set(key, value)
				if strings.EqualFold(key, "content-length") {
					length, err := strconv.ParseInt(value, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					request.ContentLength = length
				}
			}
			response := httptest.NewRecorder()
			owner.ServeHTTP(response, request)
			if response.Code != c.Expect.Status {
				t.Fatalf("status want %d got %d body=%s", c.Expect.Status, response.Code, response.Body.String())
			}
			for key, value := range c.Expect.Headers {
				if response.Header().Get(key) != value {
					t.Fatalf("header %s want %q got %q", key, value, response.Header().Get(key))
				}
			}
			var actual, wanted any
			if err = json.Unmarshal(response.Body.Bytes(), &actual); err != nil {
				t.Fatal(err, response.Body.String())
			}
			if err = json.Unmarshal(c.Expect.Body, &wanted); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual, wanted) {
				t.Fatalf("body want %s got %s", c.Expect.Body, response.Body.String())
			}
			if !c.Expect.WholeFixtureUnchanged {
				t.Fatal("unhandled false inventory contract")
			}
			if !reflect.DeepEqual(before, originalTreeFacts(t, root)) || !reflect.DeepEqual(beforeHome, originalTreeFacts(t, home)) {
				t.Fatal("HTTP request changed fixture inventory")
			}
			if calls != 0 {
				t.Fatal("process owner invoked", calls)
			}
			digest := sha256.Sum256(source)
			observation := map[string]any{"id": c.ID, "definitionSHA256": hex.EncodeToString(digest[:]), "checked": []string{"status", "headers", "body", "wholeFixtureUnchanged"}, "actualStatus": response.Code, "actualHeaders": response.Header(), "actualBodyUTF8": response.Body.String(), "fixtureBefore": before, "fixtureHomeBefore": beforeHome, "fixtureUnchanged": true, "processStarts": calls, "resource": "actual in-process HTTP router; no process started"}
			bytes, err := json.Marshal(observation)
			if err != nil {
				t.Fatal(err)
			}
			t.Log("original-case-observation=" + string(bytes))
		})
	}
	if observed == 0 {
		t.Fatal("empty original HTTP selection")
	}
	t.Logf("original-route-selection=%d", observed)
}
