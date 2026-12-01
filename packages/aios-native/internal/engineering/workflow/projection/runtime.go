package projection

import (
	"bytes"
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func writable(plan j.Value) j.Value {
	for _, status := range []string{"in_progress", "pending"} {
		for _, task := range p.List(plan.Get("tasks")) {
			if p.S(task.Get("status")) == status {
				return task
			}
		}
	}
	return p.Of(nil)
}
func targetChanges(ctx context.Context, root string, targets j.Value) bool {
	targets = p.StringList(targets)
	if len(targets.Items) == 0 {
		return true
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd, cleanup, err := process.Start(ctx, process.Spec{Path: git, Args: []string{"-C", root, "diff", "--name-only"}, Cwd: root}, &stdout, &stderr)
	if err != nil {
		return false
	}
	defer cleanup()
	if err = cmd.Wait(); err != nil || ctx.Err() != nil {
		return false
	}
	names := map[string]bool{}
	for _, line := range strings.Split(stdout.String(), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			names[line] = true
		}
	}
	for _, target := range targets.Items {
		relative := p.S(target)
		if filepath.IsAbs(relative) {
			relative, err = filepath.Rel(root, relative)
			if err != nil {
				continue
			}
		}
		if names[relative] {
			return true
		}
	}
	return false
}
func meaningful(v j.Value) bool {
	for _, key := range []string{"evidence", "keyChanges"} {
		for _, item := range p.List(v.Get(key)) {
			if p.Trim(p.Or(item, "")) != "" {
				return true
			}
		}
	}
	return p.Trim(p.Or(v.Get("summary"), "")) != ""
}
func Runtime(ctx context.Context, root, operation string, input j.Value, state storage.PublicationIO) (result j.Value, logs []string) {
	logs = []string{}
	failed := func(err error, prefix string) (j.Value, []string) {
		logs = append(logs, prefix+err.Error())
		return p.Object("ok", false, "reason", err.Error()), logs
	}
	plan := state.Read()
	valid := policy.Usable(plan)
	if operation == "ensure" {
		if root == "" {
			return p.Of(nil), logs
		}
		if valid {
			return p.Object("action", "reuse", "plan", plan), logs
		}
		return p.Object("action", "none", "plan", nil), logs
	}
	if root == "" && operation != "mark" {
		return p.Object("ok", false, "reason", "root-required"), logs
	}
	if !valid {
		reason := "no-active-plan"
		if operation == "sync" {
			reason = "no-active-policy-plan"
		}
		return p.Object("ok", false, "reason", reason), logs
	}
	switch operation {
	case "mark":
		task := writable(plan)
		if task.Nullish() {
			return p.Object("ok", false, "reason", "no-open-task", "plan", plan), logs
		}
		if p.S(task.Get("status")) == "in_progress" {
			return p.Object("ok", true, "action", "already", "task", task, "plan", plan), logs
		}
		next, err := state.Task(p.S(task.Get("id")), p.Object("status", "in_progress"))
		if err != nil {
			return failed(err, "[plan-runtime] mark in_progress skipped: ")
		}
		logs = append(logs, "[plan-runtime] task "+p.S(task.Get("id"))+" -> in_progress")
		return p.Object("ok", true, "action", "in_progress", "task", writable(next), "plan", next), logs
	case "verify":
		if p.Trim(p.Or(input.Get("artifactPath"), "")) != "" {
			if _, err := state.Evidence("path", p.S(input.Get("artifactPath"))); err != nil {
				return failed(err, "[plan-runtime] verification evidence skipped: ")
			}
		}
		report := input.Get("report")
		summary := "quality-gate recorded"
		if report.Truthy() {
			status := "failed"
			if report.Get("ok").Truthy() {
				status = "passed"
			}
			summary = fmt.Sprintf("quality-gate %s %s; checks=%d", p.S(p.Or(report.Get("mode"), "full")), status, len(p.List(report.Get("results"))))
		}
		if _, err := state.Evidence("test", summary); err != nil {
			return failed(err, "[plan-runtime] verification evidence skipped: ")
		}
		if report.Truthy() && report.Get("ok").Truthy() {
			task := p.Of(nil)
			for _, item := range p.List(state.Read().Get("tasks")) {
				if p.S(item.Get("status")) == "in_progress" {
					task = item
					break
				}
			}
			if !task.Nullish() {
				if _, err := state.Task(p.S(task.Get("id")), p.Object("status", "done")); err != nil {
					return failed(err, "[plan-runtime] verification evidence skipped: ")
				}
				logs = append(logs, "[plan-runtime] verification pass → task "+p.S(task.Get("id"))+" done")
			} else {
				logs = append(logs, "[plan-runtime] verification pass but no in_progress task; leaving plan unchanged")
			}
		}
		return p.Object("ok", true, "plan", state.Read(), "progress", p.Progress(state.Read())), logs
	case "sync":
		outcome := input.Get("outcome")
		name := p.S(p.Or(j.Str(p.Trim(p.Or(outcome.Get("outcome"), ""))), "unknown"))
		hard := p.Includes("failed|blocked", name) || p.Includes("runtime-error|safety-gate|no-progress|tool-error", p.S(outcome.Get("failureClass")))
		success := !hard && (outcome.Get("ok").Kind == j.Boolean && outcome.Get("ok").Bool || p.Includes("success|completed|done|progress|continue", name) || outcome.Get("shouldStop").Kind == j.Boolean && outcome.Get("shouldStop").Bool && !outcome.Get("failureClass").Truthy() && name != "stopped")
		taskID := p.Trim(p.Or(input.Get("taskId"), p.Or(outcome.Get("taskId"), "")))
		iteration := p.Default(input.Get("iteration"), 0).JSString()
		lines := []string{}
		for _, item := range p.List(outcome.Get("evidence")) {
			if text := p.Trim(p.Or(item, "")); text != "" {
				lines = append(lines, text)
			}
		}
		if text := p.Trim(p.Or(outcome.Get("summary"), "")); text != "" {
			units := text16.Units(text)
			if len(units) > 240 {
				text = text16.FromUnits(units[:240])
			}
			lines = append(lines, "iter="+iteration+" outcome="+name+": "+text)
		}
		for i, line := range lines {
			if i >= 5 {
				break
			}
			_, _ = state.Evidence("note", line)
		}
		task := p.Of(nil)
		for _, item := range p.List(plan.Get("tasks")) {
			if p.S(item.Get("id")) == taskID {
				task = item
				break
			}
		}
		if hard {
			if taskID == "" {
				for _, item := range p.List(plan.Get("tasks")) {
					if p.S(item.Get("status")) == "in_progress" {
						taskID = p.S(item.Get("id"))
						break
					}
				}
			}
			if taskID != "" {
				if _, err := state.Task(taskID, p.Object("status", "blocked")); err != nil {
					return failed(err, "[plan-runtime] sync skipped: ")
				}
				logs = append(logs, "[plan-runtime] task "+taskID+" -> blocked (iter="+iteration+")")
			}
		} else if success && !task.Nullish() {
			if meaningful(outcome) && targetChanges(ctx, root, task.Get("targets")) {
				if _, err := state.Task(taskID, p.Object("status", "done")); err != nil {
					return failed(err, "[plan-runtime] sync skipped: ")
				}
				logs = append(logs, "[plan-runtime] task "+taskID+" -> done (iter="+iteration+")")
			} else {
				logs = append(logs, "[plan-runtime] task "+taskID+" success received but evidence/target-changes missing; leaving open")
			}
		} else if success && taskID == "" {
			logs = append(logs, "[plan-runtime] success without explicit taskId; evidence recorded, no task marked done")
		}
		var resolved any = taskID
		if taskID == "" {
			resolved = nil
		}
		return p.Object("ok", true, "plan", state.Read(), "progress", p.Progress(state.Read()), "taskId", resolved, "outcome", name), logs
	}
	return p.Object("ok", false, "reason", "unknown runtime operation"), logs
}
