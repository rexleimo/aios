package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestVerifierComposesOriginalHistoricalControls(t *testing.T) {
	module, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(t.TempDir(), "historical-controls.test.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "test", "-c", "-o", executable, "./internal/process/supervisor")
	build.Dir = module
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build original historical controls: %v %s", err, output)
	}
	args := []string{"-test.v", "-test.count=1", "-test.run=^TestJobResource(Join|Cancellation)AfterHistoricalExit$"}
	cwd := filepath.Join(module, "internal/process/supervisor")
	// 原客户端继续即时观察；负对照必须仍复现原两项历史 PID 前置条件失败。
	t.Run("ordinary-owner-keeps-live-observation", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		owner, err := process.StartOwned(ctx, process.Spec{Path: executable, Args: args, Cwd: cwd}, nil, &stdout, &stderr)
		if err != nil {
			t.Fatal(err)
		}
		defer owner.Close()
		termination, waitErr := owner.Wait()
		if waitErr == nil || termination.ChildExit != 1 || termination.State != "exited-clean" || termination.CleanupError != nil || !termination.ReadersJoined || !termination.InputJoined || !termination.OwnedTreeGone {
			t.Fatalf("default owner negative control missing: %+v %v %s %s", termination, waitErr, stdout.String(), stderr.String())
		}
		proof := termination.JobProof
		if proof == nil || !proof.ResourceClean || !proof.JobClosed || proof.HistoricalCoverage != "complete" || proof.HeldHandles != proof.TotalProcesses || proof.HeldHandles != proof.VerifiedHeldHandles || proof.HeldHandles != proof.SignaledHeldHandles {
			t.Fatalf("default retained HANDLE contract changed: %+v", proof)
		}
		for _, name := range []string{"TestJobResourceJoinAfterHistoricalExit", "TestJobResourceCancellationAfterHistoricalExit"} {
			if !strings.Contains(stdout.String(), "--- FAIL: "+name) {
				t.Fatalf("original negative control absent: %s\n%s", name, stdout.String())
			}
		}
		if !strings.Contains(stdout.String(), "historical lookup is still available; RED precondition absent") {
			t.Fatalf("wrong negative-control failure: %s", stdout.String())
		}
	})
	t.Run("verification-preserves-real-historical-loss", func(t *testing.T) {
		directory := t.TempDir()
		bindings := []source{}
		for _, file := range []string{executable, filepath.Join(cwd, "resource_contract_windows_test.go"), filepath.Join(cwd, "members_windows.go"), filepath.Join(cwd, "windows.go")} {
			digest, err := fingerprint(file)
			if err != nil {
				t.Fatal(err)
			}
			bindings = append(bindings, source{Path: file, SHA256: digest})
		}
		current, err := startRun(directory, specification{Path: executable, Args: args, Cwd: cwd, TimeoutMS: 20000, Sources: bindings, OpenInput: true})
		if err != nil {
			t.Fatal(err)
		}
		defer current.cancel()
		select {
		case <-current.done:
		case <-time.After(25 * time.Second):
			t.Fatal("verification did not join original historical controls")
		}
		if current.persistError != nil {
			t.Fatal(current.persistError)
		}
		observed := current.result
		output, err := os.ReadFile(observed.Stdout.Path)
		if err != nil {
			t.Fatal(err)
		}
		if observed.Verification != "passed" || observed.Termination.ChildExit != 0 || observed.WaitError != "" || observed.CloseError != "" || len(observed.SourceDrift) != 0 || observed.Termination.CleanupError != nil || !observed.Termination.ReadersJoined || !observed.Termination.InputJoined || !observed.Termination.OwnedTreeGone {
			t.Fatalf("managed historical verification failed: %+v\n%s", observed, output)
		}
		proof := observed.Termination.JobProof
		if proof == nil || !proof.ResourceClean || !proof.JobClosed || !proof.Frozen || !proof.InventorySealed || !proof.AccountingObserved || !proof.FinalAccountingObserved || !proof.MembershipStable || proof.TotalProcesses != proof.FinalTotalProcesses || proof.FinalActiveProcesses != 0 || proof.HistoricalCoverage != "partial" || len(proof.UnavailableHistorical) != 0 || proof.ObservationPhase != "frozen-current" || proof.UnobservedHistorical == 0 || proof.UnobservedHistorical != proof.TotalProcesses-proof.HeldHandles || proof.BirthNotifications != proof.TotalProcesses || proof.HeldHandles == 0 || proof.HeldHandles != proof.VerifiedHeldHandles || proof.HeldHandles != proof.SignaledHeldHandles {
			t.Fatalf("managed original Job/held HANDLE proof missing: %+v", proof)
		}
		for _, name := range []string{"TestJobResourceJoinAfterHistoricalExit", "TestJobResourceCancellationAfterHistoricalExit"} {
			if !strings.Contains(string(output), "--- PASS: "+name) {
				t.Fatalf("original historical control did not pass: %s\n%s", name, output)
			}
		}
		for _, stream := range []outputFile{observed.Stdout, observed.Stderr} {
			digest, err := fingerprint(stream.Path)
			if err != nil || digest != stream.SHA256 {
				t.Fatal("verification output binding failed", err)
			}
		}
		if raw, err := os.ReadFile(observed.ResultPath); err != nil || !bytes.Contains(raw, []byte(`"verification":"passed"`)) {
			t.Fatalf("successful terminal persistence missing: %v %s", err, raw)
		}
		t.Logf("original controls PASS; actual frozen Job proof=%+v", proof)
	})
}
