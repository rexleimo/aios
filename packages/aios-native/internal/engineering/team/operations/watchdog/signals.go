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
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type ObservationPort func(context.Context, p.Value) (p.Value, error)

type Input struct {
	Root, SessionDir string
	Options          p.Value
	NowMS            float64
	Observe          ObservationPort
}

func text(value p.Value) string {
	if value.Nullish() {
		return ""
	}
	return strings.TrimSpace(value.String())
}

func appendPID(pids []float64, value p.Value) []float64 {
	pid := operations.DecimalPrefix(text(value))
	if !math.IsNaN(pid) && !math.IsInf(pid, 0) && pid > 0 && !slices.Contains(pids, pid) {
		return append(pids, pid)
	}
	return pids
}

func workerPIDs(value p.Value) []float64 {
	pids := []float64{}
	var visit func(p.Value, int)
	visit = func(value p.Value, depth int) {
		if depth > 5 || value.Nullish() {
			return
		}
		if value.Kind == p.ArrayKind {
			for _, item := range value.Items {
				visit(item, depth+1)
			}
			return
		}
		if value.Kind != p.ObjectKind {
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

func age(epoch, now float64) p.Value {
	if epoch <= 0 || math.IsNaN(epoch) || math.IsInf(epoch, 0) {
		return p.Null()
	}
	return p.Num(math.Floor(math.Max(0, now-epoch) / 60000))
}

// Collect reads weak observations only. Git and process activity are supplied
// by their canonical owner; artifacts never become process or replay authority.
func Collect(ctx context.Context, in Input) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	if in.Observe == nil {
		return p.Value{}, errors.New("canonical Team watchdog observations binding unavailable")
	}
	workspace := text(p.First(in.Options.Get("workspaceRoot"), p.Str(in.Root)))
	absolute, err := filepath.Abs(workspace)
	if err != nil {
		return p.Value{}, err
	}
	workspace = absolute
	session := text(p.First(in.Options.Get("sessionId"), in.Options.Get("resumeSessionId")))
	provider := text(in.Options.Get("provider"))
	if provider == "" {
		provider = "codex"
	}
	workers := operations.DecimalPrefix(text(in.Options.Get("workers")))
	if math.IsNaN(workers) || math.IsInf(workers, 0) || workers <= 0 {
		workers = 2
	}
	dispatch := p.Null()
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
		pids = appendPID(pids, p.Num(pid))
	}
	if session != "" {
		for _, pid := range sessionPIDs(ctx, in.SessionDir) {
			pids = appendPID(pids, p.Num(pid))
		}
	}
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	pidValues := p.Arr()
	for _, pid := range pids {
		pidValues.Items = append(pidValues.Items, p.Num(pid))
	}
	facts, err := in.Observe(ctx, p.Obj(p.Field("workspaceRoot", p.Str(workspace)), p.Field("nowMs", p.Num(in.NowMS)), p.Field("workerPids", pidValues)))
	if err != nil {
		return p.Value{}, err
	}
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	jobs := dispatch.Get("dispatchRun").Get("jobRuns")
	if jobs.Kind != p.ArrayKind {
		jobs = dispatch.Get("jobRuns")
	}
	blocked := 0
	for _, job := range jobs.Items {
		if strings.ToLower(text(job.Get("status"))) == "blocked" {
			blocked++
		}
	}
	commitAge := facts.Get("commitAgeMinutes")
	if commitAge.Nullish() {
		commitAge = p.Null()
	}
	return p.Obj(
		p.Field("sessionId", p.Str(session)),
		p.Field("provider", p.Str(provider)),
		p.Field("workers", p.Num(workers)),
		p.Field("paused", p.Bool(paused)),
		p.Field("commitAgeMinutes", commitAge),
		p.Field("fileActivityAgeMinutes", age(activity, in.NowMS)),
		p.Field("logAgeMinutes", age(logs, in.NowMS)),
		p.Field("cpuState", p.First(facts.Get("cpuState"), p.Str("unknown"))),
		p.Field("workerPids", pidValues),
		p.Field("blockedJobs", p.Num(float64(blocked))),
		p.Field("rollbackArtifacts", p.Num(float64(rollbacks))),
	), nil
}

func State(signals p.Value) p.Value {
	recovery := operations.WatchdogDecision(signals)
	out := p.Obj(p.Field("sessionId", signals.Get("sessionId")))
	for _, member := range recovery.Members {
		out.Set(member.Key, member.Value)
	}
	out.Set("readiness", operations.WatchdogReadiness(recovery))
	return out
}

func Render(state p.Value) string {
	lines := []string{
		"AIOS Team Watchdog: " + p.First(state.Get("sessionId"), p.Str("(no session)")).String(),
		"Decision: " + state.Get("decision").String(),
		"",
		"Reason: " + state.Get("reason").String(),
	}
	if state.Get("readiness").Get("verdict").Truthy() {
		lines[2] = "Readiness: " + state.Get("readiness").Get("verdict").String()
	}
	actions := state.Get("nextActions")
	if actions.Kind == p.ArrayKind && len(actions.Items) > 0 {
		lines = append(lines, "Next actions:")
		for _, action := range actions.Items {
			lines = append(lines, "- "+action.String())
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
