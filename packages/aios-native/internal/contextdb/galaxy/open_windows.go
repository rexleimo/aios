package galaxy

import (
	"os/exec"
	"syscall"
)

func openBrowser(url, directory string) {
	command := exec.Command("cmd", "/c", "start", "", url)
	command.Dir = directory
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if command.Start() == nil {
		go func() { _ = command.Wait() }()
	}
}
