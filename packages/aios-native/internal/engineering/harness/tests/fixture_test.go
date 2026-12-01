package harness_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "--team-fixture=") {
			fixture(strings.TrimPrefix(arg, "--team-fixture="))
			return
		}
	}
	os.Exit(m.Run())
}
func fixture(mode string) {
	switch mode {
	case "hold":
		for {
			if stop := os.Getenv("TEAM_STOP_FILE"); stop != "" {
				if _, err := os.Stat(stop); err == nil {
					return
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
	case "grandchild", "identity-grandchild":
		bin, _ := os.Executable()
		cmd := exec.Command(bin, "--team-fixture=hold")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			os.Exit(3)
		}
		fmt.Printf("{\"child\":%d,\"grandchild\":%d,\"status\":\"completed\"}\n", os.Getpid(), cmd.Process.Pid)
		if mode == "identity-grandchild" {
			raw, _ := json.Marshal(map[string]int{"child": os.Getpid(), "grandchild": cmd.Process.Pid})
			if err := os.WriteFile(os.Getenv("TEAM_ID_FILE"), raw, 0600); err != nil {
				os.Exit(4)
			}
			time.Sleep(100 * time.Millisecond)
		}
		return
	case "timeout-json":
		fmt.Print("{\"outcome\":\"success\",\"status\":\"completed\"}\n")
		fixture("hold")
		return
	case "output":
		for {
			fmt.Println("owned output")
			time.Sleep(time.Millisecond)
		}
	case "rpc":
		reader := bufio.NewReader(os.Stdin)
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			var record map[string]any
			if json.Unmarshal(line, &record) != nil {
				continue
			}
			kind, _ := record["type"].(string)
			if kind == "get_state" {
				continue
			}
			if kind == "extension_ui_response" {
				continue
			}
			reply := map[string]any{"type": "response", "id": record["id"], "success": true, "data": map[string]any{"text": "Unicode\u2028\u2029"}}
			raw, _ := json.Marshal(reply)
			mid := len(raw) / 2
			os.Stdout.Write(raw[:mid])
			time.Sleep(time.Millisecond)
			os.Stdout.Write(raw[mid:])
			fmt.Print("\r\n")
			if kind == "prompt" {
				time.Sleep(8 * time.Millisecond)
				fmt.Print("{\"type\":\"agent_settled\"}\n")
			}
		}
	}
}
