package standards_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStandardsMissingExternalRuntime(t *testing.T) {
	fixture(t, true, false, true)
	t.Setenv("PATH", t.TempDir())
	got := native(context.Background(), []string{"--help"}, nil)
	if got.Code != 1 || got.Out != "" || !strings.Contains(got.Err, "start process:") {
		t.Fatalf("external runtime absence was not reported honestly: %#v", got)
	}
}

func TestStandardsCancellationOwnsExternalTree(t *testing.T) {
	fixture(t, true, false, true)
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	installation := t.TempDir()
	marker := filepath.Join(installation, "pids.json")
	encodedMarker, err := json.Marshal(marker)
	if err != nil {
		t.Fatal(err)
	}
	// 中文注释：仅替换外部产品的公共入口，测宿主生命周期，不把夹具当真实规则判定。
	module := "import fs from 'node:fs'; import {spawn} from 'node:child_process';\n" +
		"export async function runStandardsArgs(){const child=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{stdio:'ignore'});" +
		"fs.writeFileSync(" + string(encodedMarker) + ",JSON.stringify([process.pid,child.pid]));await new Promise(()=>{});}\n"
	write(t, filepath.Join(installation, "rex-harness", "src", "index.mjs"), module)
	t.Setenv("AIOS_ROOT_DIR", installation)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan result, 1)
	go func() { done <- native(ctx, []string{"--help"}, nil) }()
	joined := false
	defer func() {
		cancel()
		if !joined {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("owned command did not join during cleanup")
			}
		}
	}()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	var pids []byte
	for pids == nil {
		select {
		case got := <-done:
			joined = true
			t.Fatalf("command ended before external fixture started: %#v", got)
		case <-timer.C:
			t.Fatal("external fixture did not start")
		case <-tick.C:
			pids, _ = os.ReadFile(marker)
		}
	}
	cancel()
	select {
	case got := <-done:
		joined = true
		if got.Code != 1 || !strings.Contains(got.Err, "context canceled") {
			t.Fatalf("unexpected cancellation result: %#v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("canceled command did not join")
	}
	var ids []int
	if err := json.Unmarshal(pids, &ids); err != nil || len(ids) != 2 {
		t.Fatalf("invalid owned PID inventory: %s: %v", pids, err)
	}
	observer := "const p=JSON.parse(process.argv[1]);for(const id of p){try{process.kill(id,0);process.exitCode=1}catch(e){if(e.code!=='ESRCH')throw e}}"
	observeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	cmd := exec.CommandContext(observeCtx, node, "--eval", observer, string(pids))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("owned external process remains after cancellation: %v: %s", err, output)
	}
}
