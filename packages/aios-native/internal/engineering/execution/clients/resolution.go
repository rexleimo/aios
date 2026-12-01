package clients

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func Env(env []string, key string) string {
	if env == nil {
		return os.Getenv(key)
	}
	for _, pair := range env {
		k, v, ok := strings.Cut(pair, "=")
		if ok && (k == key || runtime.GOOS == "windows" && strings.EqualFold(k, key)) {
			return v
		}
	}
	return ""
}
func Lookup(command string, env []string) (string, error) {
	cwd, _ := os.Getwd()
	return lookup(command, env, cwd)
}
func lookup(command string, env []string, cwd string) (string, error) {
	paths := strings.Split(Env(env, "PATH"), string(os.PathListSeparator))
	if runtime.GOOS == "windows" {
		for i := range paths {
			paths[i] = strings.Trim(strings.TrimSpace(paths[i]), `"`)
		}
		if appData := strings.TrimSpace(Env(env, "APPDATA")); appData != "" {
			paths = append(paths, filepath.Join(appData, "npm"))
		}
	}
	if filepath.IsAbs(command) || strings.ContainsAny(command, `/\`) {
		paths = []string{""}
	}
	exts := []string{""}
	if runtime.GOOS == "windows" && filepath.Ext(command) == "" {
		raw := Env(env, "PATHEXT")
		if raw == "" {
			raw = ".COM;.EXE;.BAT;.CMD"
		}
		exts = append(exts, strings.Split(raw, ";")...)
	}
	for _, dir := range paths {
		for _, ext := range exts {
			file := command + strings.ToLower(ext)
			if dir != "" {
				file = filepath.Join(dir, file)
			}
			if !filepath.IsAbs(file) {
				file = filepath.Join(cwd, file)
			}
			info, err := os.Stat(file)
			if err == nil && !info.IsDir() && (runtime.GOOS == "windows" || info.Mode()&0111 != 0) {
				absolute, err := filepath.Abs(file)
				return absolute, err
			}
		}
	}
	return "", fmt.Errorf("executable not found")
}
func Resolve(in Invocation) (process.Spec, error) {
	file, err := lookup(in.Command, in.Caller.Env, in.Caller.CWD)
	if err != nil {
		return process.Spec{}, err
	}
	spec := process.Spec{Path: file, Args: append([]string{}, in.Args...), Cwd: in.Caller.CWD, Env: in.Caller.Env}
	if runtime.GOOS != "windows" {
		return spec, nil
	}
	ext := strings.ToLower(filepath.Ext(file))
	if isClientCommand(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))) {
		node := in.Caller.NodeExecutable
		if node == "" {
			node, _ = lookup("node", in.Caller.Env, in.Caller.CWD)
		}
		if node != "" {
			if target, prefix, ok := windowsLauncherTarget(file, node); ok {
				spec.Path, spec.Args = target, append(prefix, in.Args...)
				return spec, nil
			}
		}
	}
	if ext != ".cmd" && ext != ".bat" {
		return spec, nil
	}
	command := Env(in.Caller.Env, "COMSPEC")
	if command == "" {
		command = "cmd.exe"
	}
	spec.Path = command
	parts := []string{`"` + file + `"`}
	for _, arg := range in.Args {
		parts = append(parts, `"`+strings.ReplaceAll(arg, `"`, `\"`)+`"`)
	}
	spec.Args = nil
	spec.WindowsCommandLine = `cmd.exe /d /s /c "` + strings.Join(parts, " ") + `"`
	return spec, nil
}

func isClientCommand(command string) bool {
	for _, provider := range registry.RuntimeClientProviders() {
		names, _ := registry.CommandNames(provider)
		for _, name := range names {
			if strings.EqualFold(command, name) {
				return true
			}
		}
	}
	return false
}

// Match the original public Windows launcher resolution: quoted script first,
// then an MZ executable, then the declared package-level Node wrapper candidates.
func windowsLauncherTarget(file, node string) (string, []string, bool) {
	ext := strings.ToLower(filepath.Ext(file))
	if ext != ".cmd" && ext != ".bat" && ext != ".ps1" {
		return "", nil, false
	}
	if _, err := os.Stat(node); err != nil {
		return "", nil, false
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", nil, false
	}
	type candidate struct{ path, ext string }
	var candidates []candidate
	for _, match := range regexp.MustCompile(`["']([^"'\r\n]+?)["']`).FindAllStringSubmatch(string(raw), -1) {
		name := strings.TrimSpace(match[1])
		name = regexp.MustCompile(`(?i)%~dp0|%dp0%|\$basedir`).ReplaceAllString(name, "")
		name = strings.TrimLeft(name, `/\`)
		name = strings.NewReplacer(`\`, string(os.PathSeparator), "/", string(os.PathSeparator)).Replace(name)
		if name == "" {
			continue
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(filepath.Dir(file), name)
		}
		targetExt := strings.ToLower(filepath.Ext(name))
		if targetExt != ".js" && targetExt != ".mjs" && targetExt != ".cjs" && targetExt != ".exe" && targetExt != ".com" {
			continue
		}
		if _, err := os.Stat(name); err == nil {
			candidates = append(candidates, candidate{name, targetExt})
		}
	}
	for _, entry := range candidates {
		if entry.ext == ".js" || entry.ext == ".mjs" || entry.ext == ".cjs" {
			return node, []string{entry.path}, true
		}
	}
	for _, entry := range candidates {
		if entry.ext != ".exe" && entry.ext != ".com" {
			continue
		}
		f, err := os.Open(entry.path)
		if err == nil {
			var magic [2]byte
			n, _ := f.Read(magic[:])
			_ = f.Close()
			if n == 2 && magic == [2]byte{'M', 'Z'} {
				return entry.path, nil, true
			}
		}
		for _, name := range []string{"cli-wrapper.cjs", "cli.js", "cli.mjs", "index.js", "index.mjs"} {
			wrapper := filepath.Join(filepath.Dir(filepath.Dir(entry.path)), name)
			if _, err := os.Stat(wrapper); err == nil {
				return node, []string{wrapper}, true
			}
		}
		// Original resolver considers only the first native candidate.
		break
	}
	return "", nil, false
}
