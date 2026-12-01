package rex

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCrossProcessParametersPreserveJSONAndLargeInput(t *testing.T) {
	client := fixtureClient(t, "echo", 10*time.Second)
	params := map[string]any{"text": strings.Repeat("☃<&\"\n", 100_000), "number": json.Number("9007199254740993")}
	result, err := client.Call(context.Background(), "fixture.echo", params)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Text   string      `json:"text"`
		Number json.Number `json:"number"`
	}
	if err := json.Unmarshal(result, &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != params["text"] || got.Number.String() != "9007199254740993" {
		t.Fatal("cross-process transport changed JSON values")
	}
}

func TestCrossProcessTypedErrorAndProtocolDenials(t *testing.T) {
	t.Run("typed error", func(t *testing.T) {
		_, err := fixtureClient(t, "error", 0).Call(context.Background(), "fixture.echo", nil)
		var remote *RemoteError
		if !errors.As(err, &remote) || remote.Name != "TypeError" || string(remote.Code) != `"INVALID_OPERATION"` {
			t.Fatalf("typed domain error lost: %v", err)
		}
	})
	for _, mode := range []string{"wrong-operation", "missing-ok", "trailing", "contradictory", "nonzero-success"} {
		t.Run(mode, func(t *testing.T) {
			if _, err := fixtureClient(t, mode, 0).Call(context.Background(), "fixture.echo", nil); err == nil {
				t.Fatal("invalid public response accepted")
			}
		})
	}
}

func TestCancellationAndTimeoutReturnPromptly(t *testing.T) {
	t.Run("caller cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		client := fixtureClient(t, "hold", 10*time.Second)
		timer := time.AfterFunc(100*time.Millisecond, cancel)
		defer timer.Stop()
		defer cancel()
		started := time.Now()
		_, err := client.Call(ctx, "fixture.hold", nil)
		if !errors.Is(err, context.Canceled) || time.Since(started) > 5*time.Second {
			t.Fatalf("cancellation failed: %v", err)
		}
	})
	t.Run("deadline", func(t *testing.T) {
		_, err := fixtureClient(t, "hold", 100*time.Millisecond).Call(context.Background(), "fixture.hold", nil)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("deadline lost: %v", err)
		}
	})
}

func TestBoundedOutputAndPrivateDiagnostics(t *testing.T) {
	for _, mode := range []string{"oversize", "diagnostic-overflow"} {
		t.Run(mode, func(t *testing.T) {
			_, err := fixtureClient(t, mode, 0).Call(context.Background(), "fixture.output", nil)
			if err == nil || !strings.Contains(err.Error(), "output limit") {
				t.Fatalf("unbounded child output accepted: %v", err)
			}
		})
	}
	_, err := fixtureClient(t, "private-diagnostic", 0).Call(context.Background(), "fixture.output", nil)
	if err == nil || strings.Contains(err.Error(), "secret-") {
		t.Fatalf("protocol failure exposed child payload: %v", err)
	}
}

func TestInvalidInputFailsBeforeStartingExternalProduct(t *testing.T) {
	client, err := NewClient(Config{Executable: "missing-executable", Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, params := range []any{[]string{"array"}, make(chan int), map[string]string{"large": strings.Repeat("x", InputLimit)}} {
		if _, err := client.Call(context.Background(), "request.evaluate", params); err == nil || strings.Contains(err.Error(), "start external") {
			t.Fatalf("invalid input reached child launch: %v", err)
		}
	}
}
