package cleanup_test

import (
	"bufio"
	"context"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}
func fixtureArgs() ([]string, bool) {
	for i, a := range os.Args {
		if a == "--debug-owned-fixture" && i+1 < len(os.Args) {
			return os.Args[i+1:], true
		}
	}
	return nil, false
}
func TestInertDescendant(t *testing.T) {
	args, ok := fixtureArgs()
	if !ok {
		return
	}
	fmt.Printf("READY %d %s\n", os.Getpid(), args[0])
	for {
		time.Sleep(time.Second)
	}
}
func TestInertParent(t *testing.T) {
	args, ok := fixtureArgs()
	if !ok {
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^TestInertDescendant$", "--", "--debug-owned-fixture", args[0])
	out, e := child.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = child.Start(); e != nil {
		t.Fatal(e)
	}
	line, e := bufio.NewReader(out).ReadString('\n')
	if e != nil {
		t.Fatal(e)
	}
	fmt.Print(line)
	os.Exit(0)
}
func TestInertOutput(t *testing.T) {
	args, ok := fixtureArgs()
	if !ok {
		return
	}
	switch args[1] {
	case "partial":
		fmt.Print("/fixture/a.ts\n")
		os.Exit(2)
	case "overflow":
		fmt.Print(strings.Repeat("x", 1048577))
		os.Exit(0)
	case "timeout":
		fmt.Println("READY", args[0])
		for {
			time.Sleep(time.Second)
		}
	}
}
func TestActualExecutorFailures(t *testing.T) {
	for _, mode := range []string{"partial", "overflow", "timeout", "missing"} {
		t.Run(mode, func(t *testing.T) {
			nonce := fmt.Sprintf("debug-exec-%d", time.Now().UnixNano())
			in := instrument.Invocation{Program: os.Args[0], Args: []string{"-test.run=^TestInertOutput$", "--", "--debug-owned-fixture", nonce, mode}, Cwd: t.TempDir(), Timeout: 10 * time.Second, MaxBuffer: 1048576, WindowsHide: true}
			if mode == "timeout" {
				in.Timeout = 500 * time.Millisecond
			}
			if mode == "missing" {
				in.Program = in.Cwd + string(os.PathSeparator) + "missing-owned-program"
			}
			r := instrument.Execute(context.Background(), in)
			switch mode {
			case "partial":
				if r.Failed || r.ExitCode != 2 || string(r.Stdout) != "/fixture/a.ts\n" {
					t.Fatalf("partial result %#v", r)
				}
			case "overflow":
				if !r.Failed || len(r.Stdout) > 1048576 {
					t.Fatal("capture bound")
				}
			case "timeout":
				if !r.Failed || !strings.Contains(string(r.Stdout), nonce) {
					t.Fatal("actual started process timeout not observed")
				}
			case "missing":
				if !r.Failed {
					t.Fatal("launch failure hidden")
				}
			}
		})
	}
}
func TestActualOwnedDiscoveryProcesses(t *testing.T) {
	nonce := fmt.Sprintf("debug-owned-%d-%d", os.Getpid(), time.Now().UnixNano())
	foreign := exec.Command(os.Args[0], "-test.run=^TestInertDescendant$", "--", "--debug-owned-fixture", nonce+"-foreign")
	out, e := foreign.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = foreign.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = foreign.Process.Kill(); _ = foreign.Wait() }()
	line, e := bufio.NewReader(out).ReadString('\n')
	if e != nil || !strings.Contains(line, nonce+"-foreign") {
		t.Fatal("foreign sentinel creation proof", line, e)
	}
	invocation := instrument.Invocation{Program: os.Args[0], Args: []string{"-test.run=^TestInertParent$", "--", "--debug-owned-fixture", nonce}, Cwd: t.TempDir(), Timeout: 10 * time.Second, MaxBuffer: 1048576, WindowsHide: true}
	result := instrument.Execute(context.Background(), invocation)
	var pid int
	var echoed string
	if _, e = fmt.Sscanf(string(result.Stdout), "READY %d %s", &pid, &echoed); e != nil || echoed != nonce {
		t.Fatalf("actual argv/creation handshake absent: stdout=%q failed=%v error=%v", result.Stdout, result.Failed, e)
	}
	// PID is inspection-only. Cleanup authority stays with process.Start's created
	// group/job and the retained foreign exec.Cmd; no discovered PID is killed.
	endedAtReturn := processEnded(pid)
	if !endedAtReturn {
		t.Errorf("descendant %d still active when Execute returned", pid)
	}
	endedAfterWait := waitProcessEnded(pid)
	if !endedAfterWait {
		t.Errorf("descendant %d not joined after observation wait", pid)
	}
	if processEnded(foreign.Process.Pid) {
		t.Fatal("independent sentinel terminated")
	}
	t.Logf("owned descendant=%s endedAtReturn=%v endedAfterWait=%v; independent sentinel=%d alive; exact nonce/argv handshake retained", strconv.Itoa(pid), endedAtReturn, endedAfterWait, foreign.Process.Pid)
}
