package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var kernel = windows.NewLazySystemDLL("kernel32.dll")

type report struct {
	Mode                             string
	Controller, Service              uint32
	ConsolePIDs                      []uint32
	CreationFlags                    uint32
	ServiceFlags                     uint32
	Creation                         windows.Filetime
	StdoutConsole                    bool
	Delivery                         bool
	DeliveryError                    string
	Exit                             int
	Joined, HTTPClosed, TraceFlushed bool
	Stderr                           string
	Error                            string
}

func save(file string, r report) {
	b, _ := json.MarshalIndent(r, "", "  ")
	_ = os.WriteFile(file, b, 0600)
}
func proof(h windows.Handle) (windows.Filetime, error) {
	var creation, exit, kernel, user windows.Filetime
	e := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user)
	return creation, e
}
func pids() ([]uint32, error) {
	buf := make([]uint32, 32)
	n, _, e := kernel.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return nil, e
	}
	if n > uintptr(len(buf)) {
		return nil, fmt.Errorf("unexpected private console population %d", n)
	}
	return buf[:n], nil
}
func worker(mode, binary, dir, file string) (r report) {
	r = report{Mode: mode, Controller: uint32(os.Getpid()), CreationFlags: windows.CREATE_NEW_CONSOLE, Exit: -1}
	defer func() {
		if v := recover(); v != nil {
			r.Error = fmt.Sprint(v)
		}
		save(file, r)
	}()
	must := func(e error) {
		if e != nil {
			panic(e)
		}
	}
	before, e := pids()
	must(e)
	if len(before) != 1 || before[0] != r.Controller {
		panic(fmt.Sprintf("private console not isolated: %v", before))
	}
	// Clear any inherited ignore-Ctrl+C attribute before creating the service.
	// Our real handler protects this owned controller without disabling its child.
	enabled, _, e := kernel.NewProc("SetConsoleCtrlHandler").Call(0, 0)
	if enabled == 0 {
		panic(e)
	}
	callback := syscall.NewCallback(func(code uint32) uintptr { return 1 })
	ok, _, e := kernel.NewProc("SetConsoleCtrlHandler").Call(callback, 1)
	if ok == 0 {
		panic(e)
	}
	defer kernel.NewProc("SetConsoleCtrlHandler").Call(callback, 0)
	output, e := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	must(e)
	defer output.Close()
	var consoleMode uint32
	must(windows.GetConsoleMode(windows.Handle(output.Fd()), &consoleMode))
	r.StdoutConsole = true
	stderrPath := filepath.Join(dir, "stderr.txt")
	stderr, e := os.Create(stderrPath)
	must(e)
	defer stderr.Close()
	cmd := exec.Command(binary, "debug-hub", "--port", "0")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "USERPROFILE="+dir, "HOME="+dir)
	cmd.Stdout = output
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	if mode == "CTRL_BREAK_EVENT" {
		cmd.SysProcAttr.CreationFlags = windows.CREATE_NEW_PROCESS_GROUP
		r.ServiceFlags = windows.CREATE_NEW_PROCESS_GROUP
	}
	input, e := cmd.StdinPipe()
	must(e)
	defer input.Close()
	must(cmd.Start())
	r.Service = uint32(cmd.Process.Pid)
	handle, e := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, r.Service)
	must(e)
	defer windows.CloseHandle(handle)
	r.Creation, e = proof(handle)
	must(e)
	joined := make(chan error, 1)
	go func() { joined <- cmd.Wait() }()
	finished := false
	defer func() {
		if !finished {
			_ = windows.TerminateProcess(handle, 222)
			<-joined
			r.Joined = true
		}
		b, _ := os.ReadFile(stderrPath)
		r.Stderr = string(b)
	}()
	deadline := time.Now().Add(10 * time.Second)
	port := ""
	for time.Now().Before(deadline) {
		b, _ := os.ReadFile(stderrPath)
		text := string(b)
		mark := "HTTP API:  http://127.0.0.1:"
		if i := strings.Index(text, mark); i >= 0 {
			port = strings.SplitN(text[i+len(mark):], "/", 2)[0]
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if port == "" {
		panic("service did not become ready")
	}
	r.ConsolePIDs, e = pids()
	must(e)
	if len(r.ConsolePIDs) != 2 {
		panic(fmt.Sprintf("console isolation lost: %v", r.ConsolePIDs))
	}
	seen := map[uint32]bool{}
	for _, pid := range r.ConsolePIDs {
		seen[pid] = true
	}
	if !seen[r.Controller] || !seen[r.Service] {
		panic("console does not contain exactly retained owned worker and service")
	}
	url := "http://127.0.0.1:" + port
	client := &http.Client{Timeout: 3 * time.Second}
	payload := []byte(`{"id":"console-owned","timestamp":1,"level":"info","message":"console pending","trace":{"traceId":"console-pending","spanId":"root"}}`)
	resp, e := client.Post(url+"/api/logs/single", "application/json", bytes.NewReader(payload))
	must(e)
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		panic("ingest failed")
	}
	event, group := uintptr(0), uintptr(0)
	if mode == "CTRL_BREAK_EVENT" {
		event = 1
		group = uintptr(r.Service)
	}
	delivered, _, deliveryError := kernel.NewProc("GenerateConsoleCtrlEvent").Call(event, group)
	r.Delivery = delivered != 0
	if !r.Delivery {
		r.DeliveryError = deliveryError.Error()
		panic("ConsoleCtrl delivery failed")
	}
	select {
	case <-joined:
		finished = true
		r.Joined = true
		r.Exit = cmd.ProcessState.ExitCode()
	case <-time.After(10 * time.Second):
		panic("delivered ConsoleCtrl did not join owned service")
	}
	response, requestError := client.Get(url + "/api/health")
	if response != nil {
		response.Body.Close()
	}
	r.HTTPClosed = requestError != nil
	_, e = os.Stat(filepath.Join(dir, ".debug-hub/traces/console-pending.json"))
	r.TraceFlushed = e == nil
	if r.Exit != 130 || !r.HTTPClosed || !r.TraceFlushed {
		panic(fmt.Sprintf("signal cleanup mismatch: exit=%d closed=%t flushed=%t", r.Exit, r.HTTPClosed, r.TraceFlushed))
	}
	return r
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		worker(os.Args[2], os.Args[3], os.Args[4], os.Args[5])
		return
	}
	binary, base := os.Args[1], os.Args[2]
	self, _ := os.Executable()
	rows := []report{}
	for _, mode := range []string{"CTRL_C_EVENT", "CTRL_BREAK_EVENT"} {
		dir, e := os.MkdirTemp(base, "private-console-")
		if e != nil {
			panic(e)
		}
		file := filepath.Join(dir, "observation.json")
		cmd := exec.Command(self, "worker", mode, binary, dir, file)
		cmd.Dir = dir
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
		if e = cmd.Start(); e != nil {
			rows = append(rows, report{Mode: mode, Error: e.Error()})
			continue
		}
		h, e := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
		if e != nil {
			panic(e)
		}
		_, e = proof(h)
		if e != nil {
			panic(e)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(25 * time.Second):
			_ = windows.TerminateProcess(h, 223)
			<-done
		}
		windows.CloseHandle(h)
		b, e := os.ReadFile(file)
		if e != nil {
			rows = append(rows, report{Mode: mode, Error: e.Error()})
			continue
		}
		var row report
		_ = json.Unmarshal(b, &row)
		rows = append(rows, row)
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"rows": rows, "SIGTERM": "UNSUPPORTED: Windows GenerateConsoleCtrlEvent supports only CTRL_C_EVENT and CTRL_BREAK_EVENT; no POSIX SIGTERM delivery claimed", "userConsoleAttachedOrSignalled": false})
	for _, r := range rows {
		if r.Error != "" {
			os.Exit(1)
		}
	}
}
