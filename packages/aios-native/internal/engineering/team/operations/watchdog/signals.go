package watchdog

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type ObservationPort func(context.Context, j.Value) (j.Value, error)
type Input struct {
	Root, SessionDir string
	Options          j.Value
	NowMS            float64
	Observe          ObservationPort
}

func text(value j.Value) string {
	if value.Nullish() {
		return ""
	}
	return text16.TrimSpace(value.JSString())
}
func appendPID(pids []float64, value j.Value) []float64 {
	pid := operations.DecimalPrefix(text(value))
	if !math.IsNaN(pid) && !math.IsInf(pid, 0) && pid > 0 && !slices.Contains(pids, pid) {
		return append(pids, pid)
	}
	return pids
}
func workerPIDs(value j.Value) []float64 {
	pids := []float64{}
	var visit func(j.Value, int)
	visit = func(value j.Value, depth int) {
		if depth > 5 || value.Nullish() {
			return
		}
		if value.Kind == j.Array {
			for _, item := range value.Items {
				visit(item, depth+1)
			}
			return
		}
		if value.Kind != j.Object {
			if depth > 0 {
				pids = appendPID(pids, value)
			}
			return
		}
		for _, key := range []string{"pid", "processId", "processID", "workerPid", "childPid"} {
			pids = appendPID(pids, value.Get(key))
		}
		for _, key := range []string{"workerPids", "pids", "processes", "workers", "jobRuns", "dispatchRun", "process", "runtime", "worker", "output"} {
			visit(value.Get(key), depth+1)
		}
	}
	visit(value, 0)
	return pids
}
func age(epoch, now float64) j.Value {
	if epoch <= 0 || math.IsNaN(epoch) || math.IsInf(epoch, 0) {
		return j.Value{Kind: j.Null}
	}
	return j.Num(math.Floor(math.Max(0, now-epoch) / 60000))
}

// Collect reads weak observations only. Git and process activity are supplied
// by their canonical owner; artifacts never become process or replay authority.
func Collect(ctx context.Context, in Input) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	if in.Observe == nil {
		return j.Value{}, errors.New("canonical Team watchdog observations binding unavailable")
	}
	workspace := text(j.First(in.Options.Get("workspaceRoot"), j.Str(in.Root)))
	absolute, err := filepath.Abs(workspace)
	if err != nil {
		return j.Value{}, err
	}
	workspace = absolute
	session := text(j.First(in.Options.Get("sessionId"), in.Options.Get("resumeSessionId")))
	provider := text(in.Options.Get("provider"))
	if provider == "" {
		provider = "codex"
	}
	workers := operations.DecimalPrefix(text(in.Options.Get("workers")))
	if math.IsNaN(workers) || math.IsInf(workers, 0) || workers <= 0 {
		workers = 2
	}
	dispatch := j.Value{Kind: j.Null}
	paused := false
	logs, rollbacks := float64(0), 0
	if session != "" {
		artifacts := filepath.Join(in.SessionDir, "artifacts")
		dispatch = latestDispatch(artifacts)
		_, pauseErr := os.Stat(filepath.Join(in.SessionDir, ".pause"))
		paused = pauseErr == nil
		logs = latestMtime(ctx, in.SessionDir)
		rollbacks = rollbackCount(ctx, artifacts)
	}
	activity := latestMtime(ctx, workspace)
	pids := workerPIDs(dispatch)
	for _, pid := range workerPIDs(in.Options.Get("workers")) {
		pids = appendPID(pids, j.Num(pid))
	}
	if session != "" {
		for _, pid := range sessionPIDs(ctx, in.SessionDir) {
			pids = appendPID(pids, j.Num(pid))
		}
	}
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	pidValues := j.Arr()
	for _, pid := range pids {
		pidValues.Items = append(pidValues.Items, j.Num(pid))
	}
	facts, err := in.Observe(ctx, j.Obj(j.Field("workspaceRoot", j.Str(workspace)), j.Field("nowMs", j.Num(in.NowMS)), j.Field("workerPids", pidValues)))
	if err != nil {
		return j.Value{}, err
	}
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	jobs := dispatch.Get("dispatchRun").Get("jobRuns")
	if jobs.Kind != j.Array {
		jobs = dispatch.Get("jobRuns")
	}
	blocked := 0
	for _, job := range jobs.Items {
		if text16.RootLower(text(job.Get("status"))) == "blocked" {
			blocked++
		}
	}
	commitAge := facts.Get("commitAgeMinutes")
	if commitAge.Nullish() {
		commitAge = j.Value{Kind: j.Null}
	}
	return j.Obj(j.Field("sessionId", j.Str(session)), j.Field("provider", j.Str(provider)), j.Field("workers", j.Num(workers)), j.Field("paused", j.Bool(paused)), j.Field("commitAgeMinutes", commitAge), j.Field("fileActivityAgeMinutes", age(activity, in.NowMS)), j.Field("logAgeMinutes", age(logs, in.NowMS)), j.Field("cpuState", j.First(facts.Get("cpuState"), j.Str("unknown"))), j.Field("workerPids", pidValues), j.Field("blockedJobs", j.Num(float64(blocked))), j.Field("rollbackArtifacts", j.Num(float64(rollbacks)))), nil
}

func State(signals j.Value) j.Value {
	recovery := operations.WatchdogDecision(signals)
	out := j.Obj(j.Field("sessionId", signals.Get("sessionId")))
	for _, member := range recovery.Members {
		out.Set(member.Key, member.Value)
	}
	out.Set("readiness", operations.WatchdogReadiness(recovery))
	return out
}
func Render(state j.Value) string {
	lines := []string{"AIOS Team Watchdog: " + j.First(state.Get("sessionId"), j.Str("(no session)")).JSString(), "Decision: " + state.Get("decision").JSString(), "", "Reason: " + state.Get("reason").JSString()}
	if state.Get("readiness").Get("verdict").Truthy() {
		lines[2] = "Readiness: " + state.Get("readiness").Get("verdict").JSString()
	}
	actions := state.Get("nextActions")
	if actions.Kind == j.Array && len(actions.Items) > 0 {
		lines = append(lines, "Next actions:")
		for _, action := range actions.Items {
			lines = append(lines, "- "+action.JSString())
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
