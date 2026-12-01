package workflow

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"io"
	"strings"
)

func display(sub string, options, v j.Value, output io.Writer) error {
	json := options.Get("json").Truthy() || p.S(options.Get("format")) == "json"
	code := 0
	text := ""
	switch sub {
	case "status":
		if v.Get("active").Kind == j.Null {
			text = "no active plan\n"
		} else {
			text = "active plan [" + p.S(v.Get("status")) + "]: " + p.S(v.Get("relativePath")) + "\n"
		}
	case "start":
		label := "started"
		ledger := v.Get("ledger")
		if ledger.Kind == j.Object && !ledger.Get("created").Truthy() {
			label = "reused"
			if ledger.Get("recovered").Truthy() {
				label = "recovered"
			}
		}
		text = "plan " + label + ": " + p.S(v.Get("relativePath")) + "\n"
	case "show", "review":
		if !v.Get("ok").Truthy() {
			code = 1
		}
		text = p.S(v.Get("text"))
		if v.Get("htmlPath").Get("relativePath").Truthy() {
			text += "\nHTML review: " + p.S(v.Get("htmlPath").Get("relativePath")) + "\n"
		}
		projected := j.Obj()
		for _, key := range []string{"ok", "progress", "gate", "htmlPath", "plan"} {
			projected.Set(key, v.Get(key))
		}
		v = projected
	case "set-status":
		text = "plan status -> " + p.S(v.Get("status")) + "\n"
	case "task":
		if options.Get("proposeContext").Truthy() {
			text = "context candidates proposed; confirm the reviewed proposal with aios plan task <task-id> --confirm-context-candidates\n"
		} else {
			label := "task " + p.S(j.First(options.Get("taskId"), options.Get("title"))) + " updated"
			if options.Get("confirmContextCandidates").Truthy() {
				label = "context candidates confirmed for " + p.S(j.First(options.Get("taskId"), options.Get("title")))
			}
			text = fmt.Sprintf("%s; progress %s/%s\n", label, v.Get("progress").Get("tasksDone").JSString(), v.Get("progress").Get("tasksTotal").JSString())
		}
	case "add-evidence":
		text = fmt.Sprintf("evidence added (%d total)\n", len(p.List(v.Get("evidence"))))
	case "gate", "check-done":
		if v.Get("ok").Truthy() {
			progress := v.Get("progress")
			text = fmt.Sprintf("plan ready for done (tasks %s/%s, evidence=%s)\n", progress.Get("tasksDone").JSString(), progress.Get("tasksTotal").JSString(), progress.Get("evidenceCount").JSString())
		} else {
			code = 1
			parts := []string{}
			for _, x := range p.List(v.Get("reasons")) {
				parts = append(parts, p.S(x))
			}
			text = "plan NOT ready: " + strings.Join(parts, "; ") + "\n"
		}
	case "capability-evidence":
		text = "capability evidence -> " + p.S(v.Get("outcome")) + "; activation=" + p.S(v.Get("activationId")) + "\n"
	case "inject":
		json = false
		text = p.S(v.Get("text"))
	case "statusline":
		json = false
		text = p.S(v.Get("text")) + "\n"
	case "auto-gate", "always-on":
		text = p.S(v.Get("injection"))
	}
	if json {
		if _, err := output.Write(append(p.Bytes(v, 2), '\n')); err != nil {
			return err
		}
	} else if err := write(output, text); err != nil {
		return err
	}
	if code != 0 {
		return &statusError{code}
	}
	return nil
}
