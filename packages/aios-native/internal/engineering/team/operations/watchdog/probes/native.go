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
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Native struct{ Caller execution.LaunchContext }

func (n Native) Observe(ctx context.Context, input p.Value) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	age, err := n.commitAge(ctx, input.Get("workspaceRoot").String(), input.Get("nowMs").Number())
	if err != nil {
		return p.Value{}, err
	}
	state := "unknown"
	for _, raw := range input.Get("workerPids").Items {
		pid := raw.Number()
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
	return p.Obj(p.Field("commitAgeMinutes", age), p.Field("cpuState", p.Str(state))), nil
}

func (n Native) commitAge(ctx context.Context, root string, now float64) (p.Value, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	caller := n.Caller
	caller.CWD = root
	result, err := (clients.NativeProcess{}).Capture(ctx, clients.Invocation{Command: "git", Args: []string{"log", "-1", "--format=%ct"}, Caller: caller})
	if result.Capture != nil {
		proof := result.Capture.Proof
		if proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.InputJoined || !proof.ReadersJoined {
			return p.Value{}, errors.Join(err, errors.New("watchdog Git observation cleanup unproved"))
		}
		if cleanup := result.Capture.Close(); cleanup != nil {
			return p.Value{}, errors.Join(err, cleanup)
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return p.Value{}, ctx.Err()
		}
		return p.Null(), nil
	}
	if result.ExitCode != 0 {
		return p.Null(), nil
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
		return p.Null(), nil
	}
	seconds, parseErr := strconv.ParseFloat(text[:end], 64)
	if parseErr != nil || seconds <= 0 || math.IsInf(seconds, 0) || math.IsNaN(seconds) {
		return p.Null(), nil
	}
	return p.Num(math.Floor(math.Max(0, now-seconds*1000) / 60000)), nil
}
