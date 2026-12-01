package clients

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/clients"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	assets "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/assets/clients"
)

type Native struct {
	Platform, Home, Cwd, NodePath string
	Environment                   *v.Value
	Definitions                   []assets.Definition
}
type Options struct {
	Home, Cwd, NodePath, LockPath string
	Env                           []string
}

func New(options Options) (*app.Manager, error) {
	definitions, err := assets.Definitions()
	if err != nil {
		return nil, err
	}
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	env := object()
	supplied := map[string]string{}
	for _, pair := range options.Env {
		key, value, found := strings.Cut(pair, "=")
		if found {
			supplied[key] = value
		}
	}
	for _, key := range []string{"PATH", "HOME", "USERPROFILE", "SystemRoot", "SYSTEMROOT", "WINDIR", "TMPDIR", "TEMP", "TMP"} {
		if value, ok := supplied[key]; ok {
			env.Set(key, str(value))
		}
	}
	for _, pair := range [][2]string{{"LANG", "C"}, {"LC_ALL", "C"}, {"CI", "1"}, {"NO_COLOR", "1"}} {
		env.Set(pair[0], str(pair[1]))
	}
	if options.Home == "" {
		options.Home, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}
	if options.Cwd == "" {
		options.Cwd = os.TempDir()
	}
	if options.LockPath == "" {
		owner := "user"
		if platform != "win32" {
			owner = userID()
		}
		options.LockPath = filepath.Join(os.TempDir(), "aios-client-management-"+owner+".lock")
	}
	native := &Native{Platform: platform, Home: options.Home, Cwd: options.Cwd, NodePath: options.NodePath, Environment: env, Definitions: definitions}
	ids := []string{"claude", "codex", "pi"}
	for _, definition := range definitions {
		if _, known := packages[definition.ID]; !known {
			ids = append(ids, definition.ID)
		}
	}
	return &app.Manager{IDs: ids, Inspector: native, Runner: native, Lock: DirectoryLock{Path: options.LockPath}}, nil
}

var packages = map[string]string{"claude": "@anthropic-ai/claude-code", "codex": "@openai/codex", "pi": "@mariozechner/pi-coding-agent"}
var versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[\da-zA-Z.-]+)?(?:\+[\da-zA-Z.-]+)?$`)
var probeVersion = regexp.MustCompile(`(?i)^(?:(?:claude(?:[ -]code)?|codex(?:-cli)?|pi(?:[ -]coding[ -]agent)?)\s+)?v?(\d+\.\d+\.\d+(?:-[\da-zA-Z.-]+)?(?:\+[\da-zA-Z.-]+)?)(?:\s+\(Claude Code\))?$`)

func unsupported(kind, reason string) *v.Value {
	return object(field("kind", str(kind)), field("supported", v.NewBool(false)), field("reason", str(reason)), field("evidence", v.NewArray()))
}
func (n *Native) Inspect(ctx context.Context, id string) (*v.Value, error) {
	var executable *v.Value
	var inspectionErr error
	for _, definition := range n.Definitions {
		if definition.ID != id {
			continue
		}
		for _, name := range append([]string{definition.Command}, definition.Aliases...) {
			executable, inspectionErr = n.resolve(name)
			if inspectionErr != nil || executable != nil {
				break
			}
		}
		break
	}
	problem := ""
	source := unsupported("missing", "No executable was found in absolute PATH entries.")
	if executable != nil {
		source = n.classify(id, executable)
	}
	if inspectionErr != nil {
		problem = "Executable inspection failed; installation state cannot be verified."
		source = unsupported("unknown", problem)
	}
	version := null()
	status := "missing"
	if executable != nil {
		status = "unsupported"
	}
	_, policy := packages[id]
	if executable != nil && policy && !regexp.MustCompile(`(?i)\.(?:cmd|bat)$`).MatchString(get(executable, "realPath")) {
		output, err := n.Run(ctx, app.Command{File: get(executable, "realPath"), Args: []string{"--version"}}, app.ProbeLimits)
		if err != nil {
			status = "failed"
		} else {
			match := probeVersion.FindStringSubmatch(strings.TrimSpace(output.Stdout))
			status = "unrecognized"
			if len(match) > 1 {
				version = str(match[1])
				status = "ok"
			}
		}
	}
	if executable != nil {
		readback, err := InspectExecutable(get(executable, "path"))
		if err != nil || app.Hash(executable) != app.Hash(readback) || app.Hash(source) != app.Hash(n.classify(id, readback)) {
			problem = "Executable or installer evidence changed during inspection. Refresh before updating."
		}
	}
	if problem != "" {
		version = null()
		status = "unknown"
	}
	installed := v.NewBool(executable != nil)
	if problem != "" {
		installed = null()
	}
	if executable == nil {
		executable = null()
	}
	reason := source.Get("reason").Clone()
	if problem != "" {
		reason = str(problem)
	}
	update := object(field("supported", v.NewBool(false)), field("reason", reason))
	client := object(field("id", str(id)), field("installed", installed), field("executable", executable), field("version", version), field("versionStatus", str(status)), field("source", source), field("inventorySupported", v.NewBool(policy)), field("update", update))
	if problem == "" && status == "ok" {
		if command := n.command(id, source); command != nil {
			update = object(field("supported", v.NewBool(true)), field("reason", null()), field("command", command))
			client.Set("update", update)
		}
	}
	if !update.Get("reason").Truthy() && !update.Get("supported").Truthy() {
		update.Set("reason", str("A successful, recognized --version probe is required before updating."))
	}
	revision := app.Hash(object(field("schema", v.NewNumber(1)), field("client", client.Clone()), field("platform", str(n.Platform)), field("env", str(app.Hash(n.Environment))), field("cwd", str(n.Cwd))))
	client.Set("revision", str(revision))
	return client, nil
}

var brewPath = regexp.MustCompile(`/(?:Cellar|Caskroom|\.linuxbrew)/`)
var storePath = regexp.MustCompile(`(?i)/(?:snap|nix/store|WindowsApps)/`)

func (n *Native) classify(id string, executable *v.Value) *v.Value {
	for _, key := range []string{"path", "realPath"} {
		value := strings.ReplaceAll(get(executable, key), "\\", "/")
		if brewPath.MatchString(value) {
			return unsupported("homebrew", "Homebrew-managed installations are not supported by this updater.")
		}
		if storePath.MatchString(value) || strings.Contains(value, ".app/Contents/") {
			return unsupported("store", "Store, app-bundle, and immutable package-manager installations require their own updater.")
		}
	}
	if _, known := packages[id]; !known {
		return unsupported("unsupported", "Executable inventory is available, but source-specific updates for this client are not implemented.")
	}
	if n.Platform == "win32" {
		return unsupported("unknown", "Windows shims cannot be safely attributed to a supported installer yet.")
	}
	if source := n.npmSource(id, executable); source != nil {
		return source
	}
	nativeRoot := filepath.Join(n.Home, ".local", "share", "claude", "versions")
	if id == "claude" && filepath.Dir(get(executable, "realPath")) == nativeRoot && versionPattern.MatchString(filepath.Base(get(executable, "realPath"))) {
		source := unsupported("claude-native", "Native Claude layout is present, but layout alone does not prove official binary provenance; automatic update is disabled.")
		source.Get("evidence").Items = append(source.Get("evidence").Items, object(field("type", str("native-layout-only")), field("root", str(nativeRoot))))
		return source
	}
	return unsupported("unknown", "Install source is unverified; no update command will be guessed from the executable or config location.")
}
func (n *Native) npmSource(id string, executable *v.Value) *v.Value {
	file := get(executable, "path")
	if filepath.Base(file) != id || filepath.Base(filepath.Dir(file)) != "bin" {
		return nil
	}
	prefix := filepath.Dir(filepath.Dir(file))
	root := filepath.Join(prefix, "lib", "node_modules", filepath.FromSlash(packages[id]))
	real := get(executable, "realPath")
	if !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return nil
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return unsupported("unknown", "Global package metadata is missing, unreadable, changing, or invalid.")
	}
	if resolved != root {
		return unsupported("unknown", "Linked or relocated npm package roots are ambiguous.")
	}
	metadata, evidence, err := readMetadata(filepath.Join(root, "package.json"))
	if err != nil {
		return unsupported("unknown", "Global package metadata is missing, unreadable, changing, or invalid.")
	}
	entry := metadata.Get("bin")
	if entry == nil || entry.Kind != v.String {
		entry = entry.Get(id)
	}
	if get(metadata, "name") != packages[id] || !versionPattern.MatchString(get(metadata, "version")) || entry == nil || entry.Kind != v.String {
		return unsupported("unknown", "Global package metadata does not match the known client package.")
	}
	binPath := filepath.Join(root, entry.Text)
	if filepath.IsAbs(entry.Text) {
		binPath = filepath.Clean(entry.Text)
	}
	resolved, err = filepath.EvalSymlinks(binPath)
	if !strings.HasPrefix(binPath, root+string(filepath.Separator)) || err != nil || resolved != real {
		return unsupported("unknown", "Global package bin metadata does not match the executable.")
	}
	source := object(field("kind", str("npm-global")), field("packageName", str(packages[id])), field("packageVersion", metadata.Get("version").Clone()), field("prefix", str(prefix)), field("evidence", v.NewArray(object(field("type", str("npm-global-layout")), field("root", str(root)), field("prefix", str(prefix))), evidence)), field("supported", v.NewBool(false)), field("reason", str("The npm runner for this exact global prefix could not be verified.")))
	npmRoot := filepath.Join(prefix, "lib", "node_modules", "npm")
	npmMetadata, npmEvidence, err := readMetadata(filepath.Join(npmRoot, "package.json"))
	if err != nil {
		return source
	}
	if get(npmMetadata, "name") != "npm" || !versionPattern.MatchString(get(npmMetadata, "version")) || get(npmMetadata.Get("bin"), "npm") != "bin/npm-cli.js" {
		return source
	}
	npm, err := InspectExecutable(filepath.Join(npmRoot, "bin", "npm-cli.js"))
	if err != nil {
		return source
	}
	resolved, err = filepath.EvalSymlinks(npmRoot)
	if err != nil || get(npm, "realPath") != filepath.Join(resolved, "bin", "npm-cli.js") {
		return source
	}
	node, err := InspectExecutable(n.NodePath)
	if err != nil {
		return source
	}
	npmRunner := object(field("type", str("npm-runner")))
	for _, key := range npm.Keys() {
		npmRunner.Set(key, npm.Get(key).Clone())
	}
	nodeRunner := object(field("type", str("node-runner")))
	for _, key := range node.Keys() {
		nodeRunner.Set(key, node.Get(key).Clone())
	}
	source.Get("evidence").Items = append(source.Get("evidence").Items, npmEvidence, npmRunner, nodeRunner)
	source.Set("supported", v.NewBool(true))
	source.Set("reason", null())
	source.Set("runner", object(field("node", node.Get("realPath").Clone()), field("npm", npm.Get("realPath").Clone())))
	return source
}
func (n *Native) command(id string, source *v.Value) *v.Value {
	if !source.Get("supported").Truthy() || get(source, "kind") != "npm-global" || packages[id] == "" || get(source, "packageName") != packages[id] {
		return nil
	}
	devNull := "/dev/null"
	if n.Platform == "win32" {
		devNull = "NUL"
	}
	args := v.NewArray()
	for _, arg := range []string{get(source.Get("runner"), "npm"), "update", "--global", "--prefix", get(source, "prefix"), "--userconfig", devNull, "--globalconfig", devNull, "--registry", "https://registry.npmjs.org", "--", packages[id]} {
		args.Items = append(args.Items, str(arg))
	}
	return object(field("file", source.Get("runner").Get("node").Clone()), field("args", args), field("shell", v.NewBool(false)))
}
