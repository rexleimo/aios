package lifecycle_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	tree "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	disk "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

// The explicitly approved REPAIR-MISSING-BACKUP successor retains current bytes
// and reports failure before any delete. Historical destructive observation
// remains retained in the parent oracle archive.
func TestOriginalRepairMissingBackupCompatibility(t *testing.T) {
	root := t.TempDir()
	file := put(t, root, "config", "current\n")
	_, err := p.RollbackNativeRepair(context.Background(), tree.Store{}, root, "r1", p.RepairManifest{Kind: "native-repair", Targets: []p.RepairTarget{{Path: "config", Existed: true, Type: "file"}}}, false)
	if err == nil {
		t.Fatal("missing backup unexpectedly succeeded")
	}
	if !strings.Contains(err.Error(), "missing native repair backup") || read(t, file) != "current\n" {
		t.Fatalf("approved missing-backup successor must fail without changing current bytes: %v", err)
	}
}

func TestContinuityHookOwnership(t *testing.T) {
	const old = `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"node E:/aios/scripts/aios.mjs plan hook-user-prompt --client codex"}]},{"hooks":[{"type":"command","command":"custom"}]}]},"other":true}`
	content, err := v.Parse([]byte(`{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"node \"E:/aios/scripts/aios.mjs\" client-hook codex"}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	op := p.Operation{Kind: "json-top-level-merge", TargetPath: ".codex/hooks.json", Content: content}
	installed, err := p.Render(old, true, op, false, p.Repair{})
	if err != nil || strings.Contains(installed.Text, "hook-user-prompt") || !strings.Contains(installed.Text, "client-hook") {
		t.Fatalf("upgrade: %v %+v", err, installed)
	}
	removed, err := p.Render(installed.Text, true, op, true, p.Repair{})
	if err != nil || strings.Contains(removed.Text, "client-hook") || !strings.Contains(removed.Text, "custom") || !strings.Contains(removed.Text, "other") {
		t.Fatalf("uninstall: %v %+v", err, removed)
	}
}

func TestProjectionLifecycle(t *testing.T) {
	t.Run("PROJECTION-SHARED-AGENTS", func(t *testing.T) {
		root := t.TempDir()
		file := put(t, root, "AGENTS.md", "# personal\n")
		requests := []p.ClientProjection{}
		for _, client := range []string{"codex", "opencode", "grok"} {
			requests = append(requests, p.ClientProjection{Client: client, Request: p.Request{RootDir: root, Client: client, MetadataPath: filepath.Join(root, client+".json"), Operations: []p.Operation{{Kind: "markdown-block", TargetPath: "AGENTS.md", Content: v.NewString("# " + client)}}, ManagedTargets: []string{"AGENTS.md"}}})
		}
		plan := p.PlanClientProjections(requests)
		if len(plan[0].Request.Operations) != 1 || len(plan[1].Request.Operations) != 0 || len(plan[2].Request.Operations) != 0 {
			t.Fatal("multiple AGENTS writers")
		}
		s := p.Service{Files: disk.ProjectionStore{}}
		if err := s.ApplyClientProjections(context.Background(), requests); err != nil {
			t.Fatal(err)
		}
		first := read(t, file)
		if !strings.HasPrefix(first, "# personal\n") || strings.Count(first, p.Begin) != 1 || !strings.Contains(first, "# codex") {
			t.Fatal(first)
		}
		if err := s.ApplyClientProjections(context.Background(), requests); err != nil || read(t, file) != first {
			t.Fatalf("not idempotent %v", err)
		}
	})
	t.Run("PROJECTION-CLAUDE-STATUSLINE", func(t *testing.T) {
		root := t.TempDir()
		file := put(t, root, "settings.json", "{\"statusLine\":{\"type\":\"command\",\"command\":\"user\"}}\n")
		defaults, _ := v.Parse([]byte(`{"statusLine":{"type":"command","command":"AIOS"}}`))
		s := p.Service{Files: disk.ProjectionStore{}}
		_, err := s.Apply(context.Background(), p.Request{RootDir: root, Client: "claude", MetadataPath: filepath.Join(root, "metadata.json"), Operations: []p.Operation{{Kind: "json-default-merge", TargetPath: "settings.json", Content: defaults}}})
		if err != nil {
			t.Fatal(err)
		}
		var actual map[string]any
		if err = json.Unmarshal([]byte(read(t, file)), &actual); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(actual["statusLine"], map[string]any{"type": "command", "command": "user"}) {
			t.Fatal(actual)
		}
		// Uninstall only removes an identical default; user's field remains theirs.
		_, err = s.Apply(context.Background(), p.Request{RootDir: root, Client: "claude", Mode: "uninstall", MetadataPath: filepath.Join(root, "metadata.json"), Operations: []p.Operation{{Kind: "json-default-merge", TargetPath: "settings.json", Content: defaults}}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(read(t, file), `"user"`) {
			t.Fatal("claimed user field")
		}
	})
	t.Run("REPAIR-DRY-MANIFEST", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, ".aios/repairs/r1/manifest.json", "{\"kind\":\"native-repair\",\"dryRun\":true,\"targets\":[]}\n")
		before := identity(t, root)
		_, err := p.RollbackNativeRepair(context.Background(), tree.Store{}, root, "r1", p.RepairManifest{Kind: "native-repair", DryRun: true}, false)
		if err == nil || !strings.Contains(err.Error(), "dry-run only") || !reflect.DeepEqual(before, identity(t, root)) {
			t.Fatalf("dry rollback %v", err)
		}
	})
	t.Run("REPAIR-MISSING-BACKUP", func(t *testing.T) {
		root := t.TempDir()
		file := put(t, root, "config", "current\n")
		before := identity(t, root)
		_, err := p.RollbackNativeRepair(context.Background(), tree.Store{}, root, "r1", p.RepairManifest{Kind: "native-repair", Targets: []p.RepairTarget{{Path: "config", Existed: true}}}, false)
		if err == nil || !strings.Contains(err.Error(), "missing native repair backup") || read(t, file) != "current\n" || !reflect.DeepEqual(before, identity(t, root)) {
			t.Fatalf("missing backup %v", err)
		}
	})
}
func TestCodexTrust(t *testing.T) {
	owner, err := entry.NewConfigurationPort()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Run("PROJECTION-CODEX-ESCAPED-PATH", func(t *testing.T) {
			root := `C:\fixture space\quote"\project`
			before := "# user\r\n"
			request := p.CodexTrustRequest{RootDir: root, TargetPath: `C:\fixture-home\config.toml`, TmpDir: `C:\fixture-volatile`, Env: map[string]string{}, Previous: before}
			result, err := p.RenderCodexProjectTrust(context.Background(), owner, request)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(result.Text, before) {
				t.Fatal("unrelated CRLF bytes changed")
			}
			header := strings.Split(strings.TrimPrefix(result.Text, before), "\n")[0]
			quoted := strings.TrimSuffix(strings.TrimPrefix(header, "[projects."), "]")
			var decoded string
			if err = json.Unmarshal([]byte(quoted), &decoded); err != nil || decoded != root {
				t.Fatalf("path split %q %v", decoded, err)
			}
			again, err := p.RenderCodexProjectTrust(context.Background(), owner, p.CodexTrustRequest{RootDir: root, TargetPath: request.TargetPath, TmpDir: request.TmpDir, Env: request.Env, Previous: result.Text})
			if err != nil || again.Text != result.Text {
				t.Fatal("trust not idempotent", err)
			}
		})
	}
	if runtime.GOOS == "linux" {
		t.Run("PROJECTION-CODEX-VOLATILE", func(t *testing.T) {
			before := "# user\n"
			result, err := p.RenderCodexProjectTrust(context.Background(), owner, p.CodexTrustRequest{RootDir: "/tmp/aios-probe-X1", TargetPath: "/fixture-home/config.toml", TmpDir: "/tmp", Env: map[string]string{}, Previous: before})
			if err != nil || result.Status != "skipped" || result.Reason != "volatile-root" || result.Text != before {
				t.Fatalf("volatile trust %+v %v", result, err)
			}
		})
	}
}
