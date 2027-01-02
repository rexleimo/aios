package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func runtimeRoot(exe string) string {
	candidates := []string{
		filepath.Join(filepath.Dir(exe), "runtime"),
		filepath.Join(filepath.Dir(exe), "..", "Resources", "runtime"),
		filepath.Join(filepath.Dir(exe), "..", "resources", "runtime"),
		filepath.Join(filepath.Dir(exe), "..", "lib", "aios-console", "runtime"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(filepath.Join(candidate, "scripts", "aios-console.mjs")); err == nil && !info.IsDir() {
			absolute, err := filepath.Abs(candidate)
			if err == nil {
				return absolute
			}
		}
	}
	return ""
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	root := runtimeRoot(exe)
	if root == "" {
		fatal(fmt.Errorf("AIOS Console runtime was not found beside %s", exe))
	}

	node := filepath.Join(root, "bin", "node")
	if runtime.GOOS == "windows" {
		node += ".exe"
	}
	entry := filepath.Join(root, "scripts", "aios-console.mjs")
	args := append([]string{entry, "--root", root}, os.Args[1:]...)
	cmd := exec.Command(node, args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"AIOS_ROOT_DIR="+root,
		// The packaged Console owns its capability tree. Finder launches an app
		// with an unrelated cwd (often `/`), which would make the web UI resolve
		// capability paths such as `/scripts/aios.mjs`.
		"AIOS_PROJECT_ROOT="+root,
	)
	if runtime.GOOS == "darwin" {
		webview := filepath.Join(filepath.Dir(exe), "AIOSWebView")
		if _, statErr := os.Stat(webview); statErr == nil {
			cmd.Env = append(cmd.Env, "AIOS_CONSOLE_WEBVIEW_BIN="+webview)
		}
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fatal(err)
	}
}

func workingDirectory() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "AIOS Console:", err)
	os.Exit(1)
}
