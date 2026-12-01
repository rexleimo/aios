package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func init() {
	if len(os.Args) != 3 || os.Args[1] != "--verifier-resource-fixture" {
		return
	}
	if os.Args[2] == "leaf" {
		if _, err := os.Stdout.Write([]byte("leaf-out\x00\xff\n")); err != nil {
			os.Exit(31)
		}
		if _, err := os.Stderr.Write([]byte("leaf-err\xfe\x00\n")); err != nil {
			os.Exit(32)
		}
		os.Exit(0)
	}
	for i := 0; i < 24; i++ {
		cmd := exec.Command(os.Args[0], os.Args[1], "leaf")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(33)
		}
	}
	os.Exit(0)
}

func TestVerifierPersistsOriginalJobProof(t *testing.T) {
	dir := t.TempDir()
	bindings := []source{}
	for _, relative := range []string{"../../internal/process/supervisor/members_windows.go", "../../internal/process/supervisor/windows.go", "../../internal/process/process_windows.go"} {
		absolute, err := filepath.Abs(relative)
		if err != nil {
			t.Fatal(err)
		}
		fingerprint, err := fingerprint(absolute)
		if err != nil {
			t.Fatal(err)
		}
		bindings = append(bindings, source{Path: absolute, SHA256: fingerprint})
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	current, err := startRun(dir, specification{Path: exe, Args: []string{"--verifier-resource-fixture", "root"}, Cwd: dir, TimeoutMS: 5000, OpenInput: true, Sources: bindings})
	if err != nil {
		t.Fatal(err)
	}
	defer current.cancel()
	select {
	case <-current.done:
	case <-time.After(8 * time.Second):
		t.Fatal("owned verifier fixture deadline")
	}
	if current.persistError != nil {
		t.Fatal(current.persistError)
	}
	raw, err := os.ReadFile(current.result.ResultPath)
	if err != nil {
		t.Fatal(err)
	}
	var persisted result
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	p := persisted.Termination.JobProof
	if persisted.Verification != "passed" || persisted.WaitError != "" || persisted.CloseError != "" || len(persisted.SourceDrift) != 0 || p == nil || !p.ResourceClean || !p.JobClosed || !p.InventorySealed || !p.AccountingObserved || !p.FinalAccountingObserved || p.Authority != "original-windows-job" || !p.Frozen || !p.MembershipStable || p.TotalProcesses < 25 || p.TotalProcesses != p.FinalTotalProcesses || p.FinalActiveProcesses != 0 || p.HeldHandles != p.VerifiedHeldHandles || p.HeldHandles != p.SignaledHeldHandles {
		t.Fatalf("actual verifier proof missing: %s", raw)
	}
	for _, stream := range []struct {
		file outputFile
		want []byte
	}{{persisted.Stdout, bytes.Repeat([]byte("leaf-out\x00\xff\n"), 24)}, {persisted.Stderr, bytes.Repeat([]byte("leaf-err\xfe\x00\n"), 24)}} {
		got, err := os.ReadFile(stream.file.Path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(got)
		if !bytes.Equal(got, stream.want) || hex.EncodeToString(sum[:]) != stream.file.SHA256 {
			t.Fatal("verifier exact bytes/hash changed")
		}
	}
	t.Logf("sourceBindings=%d sourceDrift=0 actual persisted original Job proof=%+v stdout/stderr exact", len(bindings), p)
}
