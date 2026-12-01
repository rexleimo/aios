//go:build !windows

package galaxy

import (
	"os/exec"
	"runtime"
)

func openBrowser(url, directory string) {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	command := exec.Command(name, url)
	command.Dir = directory
	if command.Start() == nil {
		go func() { _ = command.Wait() }()
	}
}
