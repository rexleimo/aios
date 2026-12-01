// Command team-scenario-client is a finite external-client fixture. It emits
// configured protocol bytes only; all AIOS business behavior stays in owners.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type response struct {
	Stdout      string `json:"stdout"`
	Stderr      string `json:"stderr"`
	LastMessage string `json:"lastMessage"`
	ExitCode    int    `json:"exitCode"`
	Hold        bool   `json:"hold"`
	Grandchild  bool   `json:"grandchild"`
}
type config struct {
	Directory      string         `json:"directory"`
	Nonce          string         `json:"nonce"`
	Responses      []response     `json:"responses"`
	RPC            bool           `json:"rpc"`
	Chunked        bool           `json:"chunked"`
	LiteralUnicode bool           `json:"literalUnicode"`
	RequestUI      bool           `json:"requestUI"`
	PendingMethod  string         `json:"pendingMethod"`
	ReplyData      map[string]any `json:"replyData"`
}

func record(c config, event map[string]any) {
	event["nonce"] = c.Nonce
	event["pid"] = os.Getpid()
	event["ppid"] = os.Getppid()
	raw, _ := json.Marshal(event)
	file, err := os.OpenFile(filepath.Join(c.Directory, "events.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		panic(err)
	}
	if _, err = file.Write(append(raw, '\n')); err != nil {
		panic(err)
	}
	file.Close()
}
func emit(c config, value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	if c.LiteralUnicode {
		raw = bytes.ReplaceAll(raw, []byte(`\u2028`), []byte("\u2028"))
		raw = bytes.ReplaceAll(raw, []byte(`\u2029`), []byte("\u2029"))
	}
	ending := []byte{'\n'}
	if c.Chunked {
		ending = []byte{'\r', '\n'}
	}
	raw = append(raw, ending...)
	if c.Chunked {
		mid := len(raw) / 2
		os.Stdout.Write(raw[:mid])
		time.Sleep(time.Millisecond)
		os.Stdout.Write(raw[mid:])
	} else {
		os.Stdout.Write(raw)
	}
}
func rpc(c config) {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 16<<20)
	for scanner.Scan() {
		var request map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			panic(err)
		}
		record(c, map[string]any{"type": "rpc-command", "request": request})
		kind, _ := request["type"].(string)
		if kind == "extension_ui_response" {
			record(c, map[string]any{"type": "ui-result", "value": request})
			continue
		}
		if kind == c.PendingMethod {
			continue
		}
		if kind == "prompt" && c.RequestUI {
			emit(c, map[string]any{"type": "extension_ui_request", "id": "finite-ui", "method": "confirm", "title": "finite fixture"})
		}
		emit(c, map[string]any{"type": "response", "id": request["id"], "success": true, "data": c.ReplyData})
		if kind == "prompt" {
			emit(c, map[string]any{"type": "agent_settled"})
		}
	}
	record(c, map[string]any{"type": "stdin-eof"})
}
func main() {
	raw, err := os.ReadFile(os.Getenv("AIOS_TEAM_FINITE_CLIENT_SETUP"))
	if err != nil {
		panic(err)
	}
	var c config
	if err = json.Unmarshal(raw, &c); err != nil {
		panic(err)
	}
	if c.Directory == "" || c.Nonce == "" {
		panic("explicit finite fixture identity required")
	}
	go func() { time.Sleep(15 * time.Second); os.Exit(90) }()
	record(c, map[string]any{"type": "started", "args": os.Args[1:]})
	if os.Getenv("AIOS_TEAM_FINITE_GRANDCHILD") == "1" {
		record(c, map[string]any{"type": "grandchild-ready"})
		select {}
	}
	if c.RPC {
		rpc(c)
		return
	}
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		panic(err)
	}
	record(c, map[string]any{"type": "stdin", "bytes": len(input)})
	indexFile := filepath.Join(c.Directory, "response-index")
	index := 0
	if previous, err := os.ReadFile(indexFile); err == nil {
		index, _ = strconv.Atoi(string(previous))
	}
	if err = os.WriteFile(indexFile, []byte(strconv.Itoa(index+1)), 0600); err != nil {
		panic(err)
	}
	if len(c.Responses) == 0 {
		panic("explicit finite response required")
	}
	selected := c.Responses[min(index, len(c.Responses)-1)]
	for i, arg := range os.Args[1:] {
		if arg == "--output-last-message" && i+2 < len(os.Args) && selected.LastMessage != "" {
			file := os.Args[i+2]
			if err = os.WriteFile(file, []byte(selected.LastMessage), 0600); err != nil {
				panic(err)
			}
			record(c, map[string]any{"type": "last-message-write", "path": file})
		}
	}
	if selected.Grandchild {
		binary, _ := os.Executable()
		child := exec.Command(binary)
		child.Env = append(os.Environ(), "AIOS_TEAM_FINITE_GRANDCHILD=1")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err = child.Start(); err != nil {
			panic(err)
		}
		record(c, map[string]any{"type": "grandchild-spawned", "childPid": child.Process.Pid})
	}
	fmt.Fprint(os.Stdout, selected.Stdout)
	fmt.Fprint(os.Stderr, selected.Stderr)
	if selected.Hold {
		select {}
	}
	record(c, map[string]any{"type": "exiting", "exitCode": selected.ExitCode, "command": strings.TrimSuffix(filepath.Base(os.Args[0]), filepath.Ext(os.Args[0]))})
	os.Exit(selected.ExitCode)
}
