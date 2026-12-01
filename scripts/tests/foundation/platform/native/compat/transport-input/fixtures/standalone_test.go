package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

type boundaryObservation struct {
	Code             int
	Before, After    int
	Input            string
	InputError       string
	PointerPreserved bool
}

func boundaryFDCount() int {
	if runtime.GOOS != "linux" {
		return -1
	}
	files, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -2
	}
	return len(files)
}

func errorStatus(err error) int {
	if err == nil {
		return 0
	}
	var usage *usageError
	if errors.As(err, &usage) {
		return 2
	}
	var status interface{ ExitCode() int }
	if errors.As(err, &status) {
		return status.ExitCode()
	}
	return 1
}

func TestMain(tests *testing.M) {
	switch os.Getenv("TRANSPORT_INPUT_TEST_CHILD") {
	case "entry":
		main()
		return
	case "boundary":
		original := os.Stdin
		registry := commandRegistry(os.Stdin, os.Stdout)
		selected := registry[os.Args[1]]
		before := boundaryFDCount()
		err := runStandaloneCommand(context.Background(), selected, os.Args[2:])
		after := boundaryFDCount()
		remaining, readErr := io.ReadAll(os.Stdin)
		observation := boundaryObservation{Code: errorStatus(err), Before: before, After: after, Input: string(remaining), PointerPreserved: os.Stdin == original}
		if readErr != nil {
			observation.InputError = readErr.Error()
		}
		encoded, _ := json.Marshal(observation)
		_, _ = os.Stderr.Write(append([]byte("TRANSPORT_INPUT_BOUNDARY="), append(encoded, '\n')...))
		os.Exit(observation.Code)
	}
	os.Exit(tests.Run())
}

func childEntry(t *testing.T, mode string, args ...string) (int, string, string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = t.TempDir()
	command.Env = append(os.Environ(), "TRANSPORT_INPUT_TEST_CHILD="+mode, "AIOS_HOME="+command.Dir, "AIOS_PROJECT_STATE_DIR=", "AIOS_INTERCEPTION_METRICS=0")
	command.Stdin = strings.NewReader("unconsumed-stdin\n")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err = command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	return code, stdout.String(), stderr.String()
}

func TestStandaloneDeclaredMCPServiceInventory(t *testing.T) {
	before := boundaryFDCount()
	var services []string
	for name, selected := range commandRegistry(os.Stdin, os.Stdout) {
		if selected.service {
			services = append(services, name)
		}
	}
	sort.Strings(services)
	if !reflect.DeepEqual(services, []string{"auth", "debug-hub", "memory", "proxy", "shell"}) {
		t.Fatal("explicit service inventory changed", services)
	}
	if boundaryFDCount() != before {
		t.Fatal("registry construction acquired descriptors")
	}
}

func TestStandaloneNonServicesDelegateSelectedClosure(t *testing.T) {
	for name, selected := range commandRegistry(os.Stdin, os.Stdout) {
		if selected.service {
			continue
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			args := []string{"preserved", "arguments"}
			failure := errors.New("selected non-service result")
			called := false
			selected.run = func(actual context.Context, actualArgs []string) error {
				called = true
				if actual != ctx || !reflect.DeepEqual(actualArgs, args) {
					t.Fatal("context/arguments changed")
				}
				return failure
			}
			before := boundaryFDCount()
			original := os.Stdin
			if err := runStandaloneCommand(ctx, selected, args); err != failure || !called {
				t.Fatal("non-service was rebound", err)
			}
			if original != os.Stdin || before != boundaryFDCount() {
				t.Fatal("non-service input path changed")
			}
		})
	}
}

func TestStandaloneUsageAndNoReadServices(t *testing.T) {
	for _, name := range []string{"auth", "shell", "memory", "proxy"} {
		t.Run(name, func(t *testing.T) {
			args := []string{name, "--bad"}
			if name == "proxy" {
				args = append(args, "value")
			}
			code, stdout, stderr := childEntry(t, "boundary", args...)
			if code != 2 || stdout != "" {
				t.Fatal("original usage result changed", code, stdout, stderr)
			}
			marker := "TRANSPORT_INPUT_BOUNDARY="
			at := strings.LastIndex(stderr, marker)
			if at < 0 {
				t.Fatal("missing actual boundary observation", stderr)
			}
			var result boundaryObservation
			if err := json.Unmarshal([]byte(strings.TrimSpace(stderr[at+len(marker):])), &result); err != nil {
				t.Fatal(err)
			}
			if result.Code != 2 || result.Before != result.After || result.Input != "unconsumed-stdin\n" || result.InputError != "" || !result.PointerPreserved {
				t.Fatal("usage acquired/consumed/closed original stdin", result)
			}
		})
	}
}

func TestStandaloneMainEntryStatus(t *testing.T) {
	cases := []struct {
		name string
		args []string
		code int
		text string
	}{
		{"missing", nil, 2, "Usage: aios-native <"},
		{"unknown", []string{"unknown-transport-command"}, 2, "Usage: aios-native <"},
		{"service-usage", []string{"shell", "--bad"}, 2, "Usage: aios-native shell"},
		{"capabilities", []string{"capabilities"}, 0, "\"runtime\":\"aios-native\""},
		{"interception-usage", []string{"interception"}, 2, "Usage: aios-native interception"},
		{"cli-help", []string{"cli", "--help"}, 0, "Usage: aios-native cli memo"},
		{"rex-api-error", []string{"rex-api"}, 1, "usage: aios-native rex-api"},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			code, stdout, stderr := childEntry(t, "entry", scenario.args...)
			if code != scenario.code || !strings.Contains(stdout+stderr, scenario.text) {
				t.Fatal("actual ROOT main status/output changed", code, stdout, stderr)
			}
		})
	}
}
