package main

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestWindowsIdentityPreservesOriginalClosure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	args := []string{"kept", "exactly"}
	failure := errors.New("selected Windows command error")
	original := os.Stdin
	called := false
	selected := command{service: true, run: func(actual context.Context, actualArgs []string) error {
		called = true
		if actual != ctx || !reflect.DeepEqual(actualArgs, args) {
			t.Fatal("Windows context/args changed")
		}
		return failure
	}}
	if err := runStandaloneCommand(ctx, selected, args); err != failure || !called {
		t.Fatal("Windows command was not delegated", err)
	}
	if os.Stdin != original {
		t.Fatal("Windows original stdin pointer changed")
	}
	if _, err := original.Stat(); err != nil {
		t.Fatal("Windows original stdin closed", err)
	}
}

func TestWindowsWorkerPrecedesCommandDispatch(t *testing.T) {
	code, stdout, stderr := childEntry(t, "entry", "--process-worker", "0")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid process worker startup handle") || strings.Contains(stderr, "Usage: aios-native") {
		t.Fatal("Worker entered command/stdin adaptation path", code, stdout, stderr)
	}
}
