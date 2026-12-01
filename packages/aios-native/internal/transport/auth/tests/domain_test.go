package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	p "github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/presentation"
)

func TestFiveCredentialVerbsStateAndPresentation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "store.json")
	writeState(t, file, fixtureData{Entries: map[string]string{}})
	config := auth.Config{Credentials: fixtureStore(file)}
	cli := func(args ...string) (string, bool) {
		t.Helper()
		var out, errout bytes.Buffer
		err := auth.RunCLI(context.Background(), args, config, &out, &errout)
		require(t, !strings.Contains(errout.String(), "fixture-private-payload"), "unsafe CLI diagnostics")
		return out.String(), err == nil
	}
	_, ok := cli("set-username", "xiaohongshu", "用户<>&", "ignored")
	require(t, ok, "username set failed")
	secret := "\u001c\u0085 value-'\\\"-<&> \u001f"
	_, ok = cli("set", "xiaohongshu", "default", secret, "ignored")
	require(t, ok, "password set failed")
	out, ok := cli("get", "xiaohongshu")
	require(t, ok && out == "value-'\\\"-<&>\n", "get output/state differs")
	out, ok = cli("list")
	expected := "[\n  {\n    \"site\": \"xiaohongshu\",\n    \"account\": \"default\",\n    \"username\": \"用户<>&\",\n    \"has_password\": true\n  }\n]\n"
	require(t, ok && out == expected, "list JSON differs")
	_, ok = cli("set", "xiaohongshu", "", "empty-account")
	require(t, ok, "empty account write failed")
	out, ok = cli("get", "xiaohongshu", "")
	require(t, ok && out == "empty-account\n", "empty account was defaulted")
	out, ok = cli("delete", "xiaohongshu")
	require(t, ok && out == "deleted\n", "delete failed")
	out, ok = cli("delete", "xiaohongshu")
	require(t, ok && out == "deleted\n", "missing delete failed")
	out, ok = cli("get", "xiaohongshu")
	require(t, !ok && out == "", "missing get false success")
	out, ok = cli("list")
	require(t, ok && strings.Contains(out, `"has_password": false`) && strings.Contains(out, "用户<>&"), "username-only entry lost")
}

func TestCredentialFailuresAndNoSuccessBeforeCommit(t *testing.T) {
	for _, fail := range []string{"add-generic-password", "delete-generic-password", "jimeng", "denied", "invalid"} {
		t.Run(fail, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "store.json")
			writeState(t, file, fixtureData{Entries: map[string]string{entry("xiaohongshu", "default", "password"): "fixture-secret"}, Fail: fail})
			args := []string{"set", "xiaohongshu", "default", "replacement"}
			if fail == "jimeng" {
				args = []string{"list"}
			}
			if fail == "invalid" {
				args = []string{"get", "xiaohongshu"}
			}
			var out, errout bytes.Buffer
			err := auth.RunCLI(context.Background(), args, auth.Config{Credentials: fixtureStore(file)}, &out, &errout)
			require(t, err != nil && out.Len() == 0, "operation emitted false success")
			require(t, !strings.Contains(errout.String(), "fixture-private-payload") && !strings.Contains(errout.String(), "fixture-secret"), "raw credential diagnostic escaped")
			if fail == "add-generic-password" || fail == "delete-generic-password" {
				data, _ := osReadState(file)
				_, exists := data.Entries[entry("xiaohongshu", "default", "password")]
				require(t, exists == (fail == "delete-generic-password"), "delete-then-add resulting state incorrect")
			}
		})
	}
}

func TestCredentialUsageAndPlatformBoundary(t *testing.T) {
	for _, args := range [][]string{nil, {"other"}, {"set"}, {"get"}, {"delete"}, {"set-username"}} {
		var out, errout bytes.Buffer
		err := auth.RunCLI(context.Background(), args, auth.Config{}, &out, &errout)
		require(t, err != nil && out.Len() == 0 && strings.HasPrefix(errout.String(), "error: "), "usage must fail before credential access")
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		return
	} // Supported platforms use real OS credential stores; unsupported platforms fail honestly.
	for _, args := range [][]string{{"set", "jimeng", "default", "synthetic"}, {"get", "jimeng"}, {"list"}, {"delete", "jimeng"}, {"set-username", "jimeng", "u"}} {
		var out, errout bytes.Buffer
		err := auth.RunCLI(context.Background(), args, auth.DefaultConfig(), &out, &errout)
		require(t, err != nil && out.Len() == 0 && errout.String() == "error: "+credentials.ErrPlatform.Error()+"\n", "unsupported platform must fail honestly")
	}
}

func TestPythonStripAndUTF16Presentation(t *testing.T) {
	for _, r := range []rune{'\t', '\n', 0x1c, 0x1f, 0x85, 0xa0, 0x1680, 0x200a, 0x2028, 0x202f, 0x205f, 0x3000} {
		require(t, credentials.Strip(string(r)+"v"+string(r)) == "v", "Python whitespace mismatch")
	}
	require(t, credentials.Strip("\ufeffv\ufeff") == "\ufeffv\ufeff", "BOM incorrectly stripped")
	var raw string
	// Decode lone surrogate through the existing text16 owner via actual service.
	service, _ := auth.NewService(auth.Config{})
	result, problem := service.Call(context.Background(), "browser_configure_credentials", json.RawMessage(`{"site":"jimeng","account":"\ud800中😀\u007f<>&"}`))
	require(t, problem == nil, "configure JSON rejected")
	data, _ := json.Marshal(result)
	require(t, json.Unmarshal(data, new(any)) == nil, "invalid result envelope")
	value := result.(map[string]any)["content"].([]map[string]any)[0]["text"]
	raw = string(value.(text16.String))
	require(t, strings.Contains(raw, `\ud800\u4e2d\ud83d\ude00\u007f<>&`), "exact Python escapes lost")
	require(t, p.Quote("中😀\x7f<>&") == `"\u4e2d\ud83d\ude00\u007f<>&"`, "Python quote mismatch")
}

func TestCredentialRunnerCancellation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "store.json")
	writeState(t, file, fixtureData{Entries: map[string]string{}, Fail: "timeout"})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := fixtureStore(file).Read(ctx, credentials.Key{Site: "jimeng", Account: "default", Kind: "password"})
	require(t, errors.Is(err, context.DeadlineExceeded) && time.Since(start) < 2*time.Second, "runner did not abort owned process")
}

func TestMissingUtilityAndTypedCommandTimeout(t *testing.T) {
	file := filepath.Join(t.TempDir(), "store.json")
	store := credentials.NewKeychain(credentials.CommandRunner{Executable: filepath.Join(t.TempDir(), "missing-security")})
	_, err := store.Exists(context.Background(), credentials.Key{Site: "jimeng", Account: "default", Kind: "password"})
	require(t, errors.Is(err, credentials.ErrUnavailable), "missing utility not classified unavailable")
	writeState(t, file, fixtureData{Entries: map[string]string{}, Fail: "timeout"})
	start := time.Now()
	_, err = fixtureStore(file).Exists(context.Background(), credentials.Key{Site: "jimeng", Account: "default", Kind: "password"})
	require(t, errors.Is(err, credentials.ErrTimeout) && time.Since(start) < 7*time.Second, "OS command timeout not enforced/classified")
}

func TestGapSetUsernameMutationPreservesOtherEntries(t *testing.T) {
	for _, site := range []string{"xiaohongshu", "jimeng"} {
		for _, fail := range []string{"", "denied", "delete-generic-password", "add-" + "generic-password", "failed-add"} {
			file := filepath.Join(t.TempDir(), "state.json")
			entries := map[string]string{entry(site, "default", "password"): "private-gap-password", entry(site, "custom", "password"): "private-gap-custom", entry(site, "custom", "username"): "custom-user", entry(site, "default", "username"): "old-user"}
			writeState(t, file, fixtureData{Entries: entries, Fail: fail})
			var out, errout bytes.Buffer
			exe, _ := os.Executable()
			cmd := exec.Command(exe, "--auth-fixture", "cli", file, "http://127.0.0.1:1", "set-username", site, "changed-user", "ignored")
			cmd.Stdout = &out
			cmd.Stderr = &errout
			err := cmd.Run()
			expected := map[string]string{}
			for k, v := range entries {
				expected[k] = v
			}
			if fail == "" {
				expected[entry(site, "default", "username")] = "changed-user"
				require(t, err == nil && out.String() == "ok\n" && errout.Len() == 0, "username success output differs")
			} else {
				if fail == "add-"+"generic-password" || fail == "failed-add" {
					delete(expected, entry(site, "default", "username"))
				}
				diagnostic := "error: Credential access denied.\n"
				if fail == "failed-add" {
					diagnostic = "error: Credential operation failed.\n"
				}
				require(t, err != nil && out.Len() == 0 && errout.String() == diagnostic, "username failure output differs")
			}
			actual, e := osReadState(file)
			require(t, e == nil && reflect.DeepEqual(actual.Entries, expected), "username mutation changed password/nondefault state or invented rollback")
		}
	}
	t.Log("set_username_child_process_cases=10 successful_denied_failed=true password_nondefault_preserved=true rollback_not_invented=true")
}

func TestFileStoreCLIEndToEnd(t *testing.T) {
	store := credentials.NewFileStore(filepath.Join(t.TempDir(), "credentials.json"))
	config := auth.Config{Credentials: store}
	run := func(args ...string) (string, string, error) {
		t.Helper()
		var out, errout bytes.Buffer
		err := auth.RunCLI(context.Background(), args, config, &out, &errout)
		return out.String(), errout.String(), err
	}
	if out, _, err := run("get", "jimeng"); err == nil || out != "" {
		t.Fatalf("missing get succeeded: out=%q err=%v", out, err)
	}
	if out, _, err := run("set-username", "jimeng", "demo-user"); err != nil || out != "ok\n" {
		t.Fatalf("set-username failed: out=%q err=%v", out, err)
	}
	if out, _, err := run("set", "jimeng", "default", "first-secret"); err != nil || out != "ok\n" {
		t.Fatalf("set failed: out=%q err=%v", out, err)
	}
	if out, _, err := run("set", "jimeng", "default", "second-secret"); err != nil || out != "ok\n" {
		t.Fatalf("overwrite failed: out=%q err=%v", out, err)
	}
	if out, _, err := run("get", "jimeng"); err != nil || out != "second-secret\n" {
		t.Fatalf("get after overwrite: out=%q err=%v", out, err)
	}
	if out, _, err := run("list"); err != nil || !strings.Contains(out, `"site": "jimeng"`) || !strings.Contains(out, `"username": "demo-user"`) || !strings.Contains(out, `"has_password": true`) {
		t.Fatalf("list output differs: out=%q err=%v", out, err)
	}
	if out, _, err := run("delete", "jimeng"); err != nil || out != "deleted\n" {
		t.Fatalf("delete failed: out=%q err=%v", out, err)
	}
	if out, _, err := run("get", "jimeng"); err == nil || out != "" {
		t.Fatalf("get after delete succeeded: out=%q err=%v", out, err)
	}
}
