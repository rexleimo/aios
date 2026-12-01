package plugins_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	a "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/plugins"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	i "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/integrations"
	m "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/management"
	e "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry/plugin"
)

func pluginFile(t *testing.T, root, name, text string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func readPluginFile(t *testing.T, root, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func pluginCLI(t *testing.T, c e.Config, args ...string) *v.Value {
	t.Helper()
	var output bytes.Buffer
	if err := e.Run(context.Background(), append(args, "--json"), &output, c); err != nil {
		t.Fatalf("plugin %v: %v %s", args, err, output.String())
	}
	return parse(t, output.String())
}
func TestPluginPublicLocalPersistenceAndPanelIsolation(t *testing.T) {
	root := t.TempDir()
	c := e.Config{ProjectRoot: root}
	if result := pluginCLI(t, c, "list", "--not-a-flag"); len(result.Get("plugins").Items) != 0 {
		t.Fatal(result)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatal("list created paths")
	}
	manifest := `{"schemaVersion":1,"id":"fixture","version":"1.2.3","contributes":{"panels":[{"id":"note","href":"/fixture","ui":{"entry":"note.html"}},{"id":"escape","href":"/escape","ui":{"entry":"../outside.html"}}]}}`
	pluginFile(t, root, "fixtures/plugin/manifest.json", manifest)
	pluginFile(t, root, "fixtures/plugin/note.html", "<b>inert</b>")
	pluginFile(t, root, "fixtures/outside.html", "must not read")
	before, _ := os.Stat(filepath.Join(root, "fixtures/plugin/manifest.json"))
	installed := pluginCLI(t, c, "install", "--id", "fixture", "--manifest", "fixtures/plugin")
	if installed.Get("installed").Text != "fixture" || installed.Get("applied").Get("panels").Numeric != 2 {
		t.Fatal(installed)
	}
	views := parse(t, readPluginFile(t, root, ".aios/gateway/plugin-views.json")).Get("views").Items
	if views[0].Get("ui").Get("html").Text != "<b>inert</b>" || views[1].Get("ui").Get("error").Text != "Plugin UI path must stay inside the plugin directory." {
		t.Fatal(views)
	}
	after, _ := os.Stat(filepath.Join(root, "fixtures/plugin/manifest.json"))
	if !before.ModTime().Equal(after.ModTime()) || readPluginFile(t, root, "fixtures/plugin/manifest.json") != manifest {
		t.Fatal("manifest mutated")
	}
	pluginCLI(t, c, "disable", "--id", "fixture")
	if len(pluginCLI(t, c, "list").Get("plugins").Items) != 0 {
		t.Fatal("disabled plugin visible")
	}
	pluginCLI(t, c, "enable", "--id", "fixture")
	if len(pluginCLI(t, c, "list").Get("plugins").Items) != 1 {
		t.Fatal("enabled plugin missing")
	}
	pluginCLI(t, c, "remove", "--id", "fixture")
	if len(pluginCLI(t, c, "list").Get("plugins").Items) != 0 {
		t.Fatal("removed plugin remains")
	}
	if readPluginFile(t, root, "fixtures/plugin/note.html") != "<b>inert</b>" {
		t.Fatal("remove deleted plugin source")
	}
}

type pluginFaultFiles struct {
	a.LocalFiles
	denyRegistry bool
	renameSuffix string
}

func (f pluginFaultFiles) WriteFile(name string, raw []byte, mode os.FileMode) error {
	if f.denyRegistry && strings.Contains(name, "plugins.json.tmp-") {
		return &os.PathError{Op: "write", Path: name, Err: syscall.EACCES}
	}
	return f.LocalFiles.WriteFile(name, raw, mode)
}
func (f pluginFaultFiles) Rename(from, to string) error {
	if f.renameSuffix != "" && strings.HasSuffix(filepath.ToSlash(to), f.renameSuffix) {
		return &os.PathError{Op: "rename", Path: to, Err: syscall.EACCES}
	}
	return f.LocalFiles.Rename(from, to)
}
func TestPluginIgnoredRegistryFailureRetainsActualState(t *testing.T) {
	root := t.TempDir()
	manifest := `{"schemaVersion":1,"id":"fixture","version":"1.2.3","contributes":{}}`
	pluginFile(t, root, "fixtures/plugin/manifest.json", manifest)
	registry := "{\"schemaVersion\":1,\"plugins\":[]}\n"
	pluginFile(t, root, "config/plugins.json", registry)
	store := a.New(root)
	store.Files = pluginFaultFiles{denyRegistry: true}
	service := m.Service{Store: store}
	result := pluginCLI(t, e.Config{ProjectRoot: root, Service: &service}, "install", "--id", "fixture", "--dir", "fixtures/plugin")
	want := parse(t, `{"ok":true,"installed":"fixture","manifest":"fixtures/plugin","contributes":{},"applied":{"panels":0,"integrations":[],"integrationErrors":[],"failedPlugins":[]}}`)
	gotBytes, _ := result.Encode("", true)
	wantBytes, _ := want.Encode("", true)
	if !bytes.Equal(gotBytes, wantBytes) || readPluginFile(t, root, "config/plugins.json") != registry || readPluginFile(t, root, "fixtures/plugin/manifest.json") != manifest {
		t.Fatalf("public/actual mismatch: %s", gotBytes)
	}
}
func TestPluginIgnoredIntegrationRenameFailures(t *testing.T) {
	raw := `{"displayName":"Sample","vendor":"Fixture","homepage":"https://example.test","skill":{"repo":"acme/sample","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","skillPath":"skill","installName":"sample"},"mcp":{"transport":"http","serverName":"sample","url":"https://example.test/mcp"}}`
	normalized, err := i.NormalizeEntry("sample", parse(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"integrations.json", "plugin-integration-sources.json"} {
		t.Run(phase, func(t *testing.T) {
			root := t.TempDir()
			pluginFile(t, root, "config/integrations.json", "{\"schemaVersion\":1,\"integrations\":{}}\n")
			pluginFile(t, root, "config/plugin-integration-sources.json", "{}\n")
			store := a.New(root)
			store.Files = pluginFaultFiles{renameSuffix: phase}
			result := store.WriteIntents(v.NewArray(v.NewObject(v.Field("id", v.NewString("sample")), v.Field("normalized", normalized), v.Field("source", v.NewString("fixture")))))
			if result.Get("error") != nil || len(result.Get("written").Items) != 1 {
				t.Fatal(result)
			}
			durable := parse(t, readPluginFile(t, root, "config/integrations.json")).Get("integrations").Get("sample")
			if (phase == "integrations.json") != (durable == nil) {
				t.Fatal("wrong first/second rename effects")
			}
			if readPluginFile(t, root, "config/plugin-integration-sources.json") != "{}\n" {
				t.Fatal("failed source sidecar changed")
			}
			if _, err := os.Stat(findPluginTemp(t, root, phase)); err != nil {
				t.Fatal("temporary residue missing", err)
			}
		})
	}
}
func findPluginTemp(t *testing.T, root, name string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, "config", name+".tmp-*"))
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	return matches[0]
}
func TestPluginRemovePreservesManualIntegration(t *testing.T) {
	root := t.TempDir()
	pluginFile(t, root, "config/integrations.json", `{"schemaVersion":1,"integrations":{"owned":{"label":"plugin"},"manual":{"label":"user"}}}`)
	pluginFile(t, root, "config/plugin-integration-sources.json", `{"owned":"fixture"}`)
	result, err := a.New(root).Remove(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Get("removedIntegrations").Items) != 1 || result.Get("removedIntegrations").Items[0].Text != "owned" {
		t.Fatal(result)
	}
	entries := parse(t, readPluginFile(t, root, "config/integrations.json")).Get("integrations")
	if len(entries.Keys()) != 1 || entries.Get("manual").Get("label").Text != "user" {
		t.Fatal(entries)
	}
}
func TestPluginOriginalFilenameContradictionIsNotHidden(t *testing.T) {
	root := t.TempDir()
	pluginFile(t, root, "fixtures/plugin/plugin.json", `{"schemaVersion":1,"id":"fixture","version":"1.2.3","contributes":{}}`)
	var output bytes.Buffer
	err := e.Run(context.Background(), []string{"install", "--id", "fixture", "--dir", "fixtures/plugin", "--json"}, &output, e.Config{ProjectRoot: root})
	var status interface{ ExitCode() int }
	if !errors.As(err, &status) || status.ExitCode() != 1 {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "manifest.json is not valid JSON or missing") {
		t.Fatal(output.String())
	}
	if _, err := os.Stat(filepath.Join(root, "config")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failure wrote configuration", err)
	}
}

func TestPluginCLIUsesOriginalECMAScriptWhitespace(t *testing.T) {
	root := t.TempDir()
	pluginFile(t, root, "fixtures/plugin/manifest.json", `{"schemaVersion":1,"id":"fixture","version":"1.2.3","contributes":{}}`)
	result := pluginCLI(t, e.Config{ProjectRoot: root}, "install", "--id", "\ufefffixture\ufeff", "--dir", "\ufefffixtures/plugin\ufeff")
	if result.Get("installed").Text != "fixture" {
		t.Fatal(result)
	}
	before := readPluginFile(t, root, "config/plugins.json")
	var output bytes.Buffer
	err := e.Run(context.Background(), []string{"install", "--id", "\u0085fixture", "--dir", "fixtures/plugin", "--json"}, &output, e.Config{ProjectRoot: root})
	var status interface{ ExitCode() int }
	if !errors.As(err, &status) || status.ExitCode() != 1 || !strings.Contains(output.String(), "!= requested") {
		t.Fatal(err, output.String())
	}
	if readPluginFile(t, root, "config/plugins.json") != before {
		t.Fatal("rejected ID mutated registry")
	}
}
