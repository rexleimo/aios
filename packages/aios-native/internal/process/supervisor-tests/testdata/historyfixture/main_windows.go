package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// This ordinary main fixture avoids retaining test-program initialization state.
func main() {
	mode, dir, nonce := os.Args[2], os.Args[3], os.Args[4]
	if mode == "live" {
		if err := os.WriteFile(filepath.Join(dir, "live-ready"), []byte(fmt.Sprint(os.Getpid())), 0600); err != nil {
			os.Exit(18)
		}
		time.Sleep(30 * time.Second)
		return
	}
	if mode == "leaf" {
		if _, err := os.Stdout.Write([]byte{'l', 'e', 'a', 'f', 0, 0xff, '\n'}); err != nil {
			os.Exit(11)
		}
		if _, err := os.Stderr.Write([]byte{'e', 'r', 'r', 0xfe, 0, '\n'}); err != nil {
			os.Exit(12)
		}
		return
	}
	if _, err := os.Stdout.Write([]byte("root-before\n")); err != nil {
		os.Exit(13)
	}
	child := exec.Command(os.Args[0], os.Args[1], "leaf", dir, nonce)
	child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		os.Exit(14)
	}
	pid := child.Process.Pid
	if err := child.Wait(); err != nil {
		os.Exit(15)
	}
	if _, err := os.Stdout.Write([]byte("root-after\n")); err != nil {
		os.Exit(16)
	}
	live := exec.Command(os.Args[0], os.Args[1], "live", dir, nonce)
	live.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
	if err := live.Start(); err != nil {
		os.Exit(19)
	}
	livePID := live.Process.Pid
	if err := live.Process.Release(); err != nil {
		os.Exit(20)
	}
	until := time.Now().Add(5 * time.Second)
	ready := false
	for time.Now().Before(until) {
		if raw, err := os.ReadFile(filepath.Join(dir, "live-ready")); err == nil && string(raw) == fmt.Sprint(livePID) {
			ready = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !ready {
		os.Exit(21)
	}
	raw, _ := json.Marshal(struct {
		PID, Descendant int
		Nonce           string
		ExitedReaped    bool
		LivePID         int
	}{os.Getpid(), pid, nonce, true, livePID})
	if err := os.WriteFile(filepath.Join(dir, "ready.json"), raw, 0600); err != nil {
		os.Exit(17)
	}
}
