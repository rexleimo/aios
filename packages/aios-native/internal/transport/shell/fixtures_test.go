package shell

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) >= 3 && os.Args[1] == "--fixture" {
		switch os.Args[2] {
		case "print":
			cwd, _ := os.Getwd()
			_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"cwd": cwd, "value": os.Args[3]})
		case "stderr":
			fmt.Fprint(os.Stdout, "stdout-value")
			fmt.Fprint(os.Stderr, "stderr-value")
			os.Exit(23)
		case "hold":
			_ = os.WriteFile(os.Args[3], []byte(strconv.Itoa(os.Getpid())), 0600)
			time.Sleep(time.Minute)
		case "tree", "background":
			child := exec.Command(os.Args[0], "--fixture", "hold", os.Args[3])
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if err := child.Start(); err != nil {
				os.Exit(2)
			}
			if os.Args[2] == "tree" {
				_ = child.Wait()
			} else {
				// 父进程退出会触发正常整树清理；先确认子进程实际启动，避免清理早于 PID 发布。
				deadline := time.Now().Add(5 * time.Second)
				for {
					pid, err := os.ReadFile(os.Args[3])
					if err == nil && string(pid) == strconv.Itoa(child.Process.Pid) {
						break
					}
					if time.Now().After(deadline) {
						_ = child.Process.Kill()
						_ = child.Wait()
						fmt.Fprintln(os.Stderr, "background fixture child did not publish PID")
						os.Exit(3)
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
		case "output":
			block := strings.Repeat("x", 65536)
			for i := 0; i < OutputLimit/len(block)+2; i++ {
				fmt.Fprint(os.Stdout, block)
			}
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fixture(args ...string) string {
	values := append([]string{os.Args[0], "--fixture"}, args...)
	for i, value := range values {
		if runtime.GOOS == "windows" {
			values[i] = `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
		} else {
			values[i] = "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
		}
	}
	return strings.Join(values, " ")
}

func waitPID(t *testing.T, file string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(file)
		if err == nil {
			pid, err := strconv.Atoi(string(b))
			if err == nil {
				return pid
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("command descendant did not start")
	return 0
}

func assertGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if !alive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	process, _ := os.FindProcess(pid)
	_ = process.Kill()
	t.Fatalf("owned descendant %d survived command cleanup", pid)
}
