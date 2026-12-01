package dashboard

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// NativeProbes calls Execution's canonical capture owner with an explicit
// version-only invocation. It never sends a prompt or starts a model turn.
type NativeProbes struct {
	Process clients.ProcessPort
	Caller  turn.LaunchContext
}

func (p NativeProbes) Probe(ctx context.Context, host string) (map[string]any, error) {
	view := map[string]any{"host": host, "registered": true, "ok": false, "status": "unsupported"}
	if host != "codex" && host != "pi" {
		return map[string]any{"host": host, "registered": false, "ok": true, "status": "unprobed", "detail": fmt.Sprintf("no probe registered for host %q", host)}, nil
	}
	if p.Process == nil {
		return nil, errors.New("Execution process owner required for host probes")
	}
	call := clients.Invocation{Command: host, Args: []string{"--version"}, Caller: p.Caller}
	if _, err := clients.Resolve(call); err != nil {
		view["detail"] = host + " is not runnable on this machine (host_unsupported): " + err.Error()
		return view, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result, err := p.Process.Capture(ctx, call)
	if result.Capture != nil {
		proof := result.Capture.Proof
		if !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined || proof.CleanupError != nil {
			return nil, errors.Join(err, proof.CleanupError, errors.New("host probe capture cleanup unproved"))
		}
		if closeErr := result.Capture.Close(); closeErr != nil {
			return nil, errors.Join(err, closeErr)
		}
	} else if err == nil {
		return nil, errors.New("host probe owned capture unavailable")
	}
	if err != nil {
		view["status"], view["detail"] = "error", "probe for "+host+" could not start: "+err.Error()
		return view, nil
	}
	output := result.ProtocolOutput + result.Diagnostics
	if !regexp.MustCompile(`[0-9]+\.[0-9]+`).MatchString(output) {
		units := text16.Units(text16.TrimSpace(output))
		view["detail"] = host + " returned an unparsable version contract (host_unsupported): " + text16.FromUnits(units[:min(200, len(units))])
		return view, nil
	}
	first := strings.Split(text16.TrimSpace(output), "\n")[0]
	view["ok"], view["status"], view["detail"] = true, "ok", host+" "+strings.TrimSuffix(first, "\r")
	return view, nil
}
