package routing_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
)

func TestOriginalWindowsLaunchersActualBytesAndOwnedLifetime(t *testing.T) {
	name := os.Getenv("EXECUTION_WINDOWS_LAUNCHER_MATRIX")
	if name == "" {
		t.Fatal("actual original Node launcher matrix required")
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var matrix struct {
		ActualNode string
		Cases      []struct {
			Name, Command string
			Args          []string
			Caller        turn.LaunchContext
			Expected      struct {
				Status         int
				Stdout, Stderr string
			}
		}
	}
	if err = json.Unmarshal(raw, &matrix); err != nil || matrix.ActualNode != "v24.16.0" {
		t.Fatalf("original runtime binding absent: %v %s", err, matrix.ActualNode)
	}
	for _, item := range matrix.Cases {
		t.Run(item.Name, func(t *testing.T) {
			got, err := (clients.NativeProcess{}).Capture(context.Background(), clients.Invocation{Command: item.Command, Args: item.Args, Caller: item.Caller})
			if got.Capture != nil {
				defer func() {
					if err := got.Capture.Close(); err != nil {
						t.Error(err)
					}
				}()
			}
			if err != nil || got.ExitCode != item.Expected.Status || got.ProtocolOutput != item.Expected.Stdout || got.Diagnostics != item.Expected.Stderr {
				t.Fatalf("actual launcher differs: exit=%d stdout=%q stderr=%q error=%v original=%+v", got.ExitCode, got.ProtocolOutput, got.Diagnostics, err, item.Expected)
			}
			if got.Capture == nil || !got.Capture.Proof.ReadersJoined || !got.Capture.Proof.InputJoined || !got.Capture.Proof.OwnedTreeGone || got.Capture.Proof.CleanupError != nil {
				t.Fatal("actual original child resources not joined")
			}
		})
	}
}
