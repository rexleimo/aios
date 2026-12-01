package main

import (
	"bytes"
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
)

func TestWindowsObservationScope(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var output bytes.Buffer
	owner, err := process.StartOwned(ctx, process.Spec{Path: executable, Args: []string{"-test.run=^$"}, Cwd: t.TempDir(), WindowsObserveAtJoin: true}, nil, &output, &output)
	if runtime.GOOS != "windows" {
		if err == nil || owner != nil || !strings.Contains(err.Error(), "requires Windows") || output.Len() != 0 {
			t.Fatalf("unsupported Windows observation was not rejected before launch: owner=%v error=%v output=%q", owner, err, output.String())
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	termination, err := owner.Wait()
	proof := termination.JobProof
	if err != nil || termination.ChildExit != 0 || termination.CleanupError != nil || !termination.ReadersJoined || !termination.InputJoined || !termination.OwnedTreeGone || proof == nil || !proof.ResourceClean || !proof.JobClosed || proof.HeldHandles < 1 || proof.HeldHandles != proof.VerifiedHeldHandles || proof.HeldHandles != proof.SignaledHeldHandles {
		t.Fatalf("explicit internal Windows observation lost ownership proof: %+v %v", termination, err)
	}
}

func TestObservationMetadataSnapshotScalars(t *testing.T) {
	// Auxiliary scalar-copy contract; no synthetic values are native Job proof.
	source := &supervisor.JobProof{ObservationPhase: supervisor.ObserveFrozenCurrent, UnobservedHistorical: 9}
	first, second := source.Snapshot(), source.Snapshot()
	first.ObservationPhase, first.UnobservedHistorical = supervisor.ObserveLive, 0
	if source.ObservationPhase != supervisor.ObserveFrozenCurrent || second.ObservationPhase != supervisor.ObserveFrozenCurrent || source.UnobservedHistorical != 9 || second.UnobservedHistorical != 9 {
		t.Fatal("observation scalar facts alias caller state")
	}
	var absent *supervisor.JobProof
	if absent.Snapshot() != nil {
		t.Fatal("POSIX absent proof became Windows observation metadata")
	}
}
