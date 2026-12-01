// Package probes observes Git age and process liveness for Team watchdogs.
// Observations never grant process ownership, termination or replay authority.
package probes

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Native struct{ Caller execution.LaunchContext }

func (n Native) Observe(ctx context.Context, input j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	age, err := n.commitAge(ctx, input.Get("workspaceRoot").JSString(), input.Get("nowMs").JSNumber())
	if err != nil {
		return j.Value{}, err
	}
	state := "unknown"
	for _, raw := range input.Get("workerPids").Items {
		pid := raw.JSNumber()
		if math.IsNaN(pid) || math.IsInf(pid, 0) || pid <= 0 || math.Trunc(pid) != pid {
			continue
		}
		if state == "unknown" {
			state = "dead"
		}
		if alive(pid) {
			state = "active"
			break
		}
	}
	return j.Obj(j.Field("commitAgeMinutes", age), j.Field("cpuState", j.Str(state))), nil
}

func (n Native) commitAge(ctx context.Context, root string, now float64) (j.Value, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	caller := n.Caller
	caller.CWD = root
	result, err := (clients.NativeProcess{}).Capture(ctx, clients.Invocation{Command: "git", Args: []string{"log", "-1", "--format=%ct"}, Caller: caller})
	if result.Capture != nil {
		proof := result.Capture.Proof
		if proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.InputJoined || !proof.ReadersJoined {
			return j.Value{}, errors.Join(err, errors.New("watchdog Git observation cleanup unproved"))
		}
		if cleanup := result.Capture.Close(); cleanup != nil {
			return j.Value{}, errors.Join(err, cleanup)
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return j.Value{}, ctx.Err()
		}
		return j.Value{Kind: j.Null}, nil
	}
	if result.ExitCode != 0 {
		return j.Value{Kind: j.Null}, nil
	}
	text := strings.TrimSpace(result.ProtocolOutput)
	end := 0
	for i, r := range text {
		if i == 0 && (r == '+' || r == '-') {
			end = i + 1
			continue
		}
		if r < '0' || r > '9' {
			break
		}
		end = i + 1
	}
	if end == 0 {
		return j.Value{Kind: j.Null}, nil
	}
	seconds, parseErr := strconv.ParseFloat(text[:end], 64)
	if parseErr != nil || seconds <= 0 || math.IsInf(seconds, 0) || math.IsNaN(seconds) {
		return j.Value{Kind: j.Null}, nil
	}
	return j.Num(math.Floor(math.Max(0, now-seconds*1000) / 60000)), nil
}
