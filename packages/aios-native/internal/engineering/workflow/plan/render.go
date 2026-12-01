package plan

import (
	"fmt"
	"html"
	"strings"
)

func icon(status string) string {
	switch status {
	case "done":
		return "✅"
	case "in_progress":
		return "🔄"
	case "blocked":
		return "⛔"
	case "skipped":
		return "⏭"
	default:
		return "☐"
	}
}
func ShowText(v Value) string {
	if v.Nullish() {
		return "No active plan.\n"
	}
	progress, gate := Progress(v), Gate(v)
	gateText := "READY for done"
	if !gate.Get("ok").Bool {
		gateText = "NOT READY — " + join(gate.Get("reasons"), "; ")
	}
	lines := []string{"╔══════════════════════════════════════════╗", "║         AIOS PLAN REVIEW (v2)            ║", "╚══════════════════════════════════════════╝", "", "Title:    " + S(v.Get("title")), "Status:   " + S(v.Get("status")), "Route:    " + S(Or(v.Get("route"), "unknown")), "Path:     " + S(Or(v.Get("relativePath"), "(none)")), fmt.Sprintf("Progress: %s/%s tasks · evidence=%s", progress.Get("tasksDone").JSString(), progress.Get("tasksTotal").JSString(), progress.Get("evidenceCount").JSString()), "Gate:     " + gateText, "", "Skills:"}
	if v.Get("skills").Kind == 0 {
		lines = append(lines, "  · (none)")
	} else {
		for _, s := range List(v.Get("skills")) {
			lines = append(lines, "  · "+s.JSString())
		}
	}
	lines = append(lines, "", "Tasks:")
	for _, t := range List(v.Get("tasks")) {
		lines = append(lines, fmt.Sprintf("  %s %s  %s  [%s]", icon(S(t.Get("status"))), S(t.Get("id")), S(t.Get("title")), S(t.Get("status"))))
		if t.Get("acceptance").Truthy() {
			lines = append(lines, "       acceptance: "+S(t.Get("acceptance")))
		}
	}
	lines = append(lines, "", "Evidence:")
	evidence := List(v.Get("evidence"))
	if len(evidence) == 0 {
		lines = append(lines, "  (none)")
	}
	if len(evidence) > 12 {
		evidence = evidence[len(evidence)-12:]
	}
	for _, e := range evidence {
		at := ""
		if e.Get("at").Truthy() {
			at = " @ " + e.Get("at").JSString()
		}
		lines = append(lines, "  · ["+S(e.Get("kind"))+"] "+S(e.Get("value"))+at)
	}
	if next := progress.Get("nextTask"); next.Truthy() {
		lines = append(lines, "", "Next: "+S(next.Get("id"))+" — "+S(next.Get("title")))
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}
func HTML(v Value) string {
	if v.Nullish() {
		return "<!doctype html><meta charset=\"utf-8\"><title>AIOS Plan</title><p>No active plan.</p>"
	}
	escape := func(v Value) string { return strings.ReplaceAll(html.EscapeString(S(v)), "&#34;", "&quot;") }
	progress, gate := Progress(v), Gate(v)
	tasks := ""
	for _, t := range List(v.Get("tasks")) {
		tasks += fmt.Sprintf("\n    <tr>\n      <td>%s</td>\n      <td><code>%s</code></td>\n      <td>%s</td>\n      <td><span class=\"st st-%s\">%s</span></td>\n      <td>%s</td>\n    </tr>", icon(S(t.Get("status"))), escape(t.Get("id")), escape(t.Get("title")), escape(t.Get("status")), escape(t.Get("status")), escape(t.Get("acceptance")))
	}
	evidence := ""
	entries := List(v.Get("evidence"))
	if len(entries) > 20 {
		entries = entries[len(entries)-20:]
	}
	for _, e := range entries {
		evidence += "\n    <li><strong>" + escape(e.Get("kind")) + "</strong> — " + escape(e.Get("value")) + "\n    <small>" + escape(e.Get("at")) + "</small></li>"
	}
	if evidence == "" {
		evidence = "<li>(none)</li>"
	}
	badge, label := "ok", "READY"
	warning := ""
	if !gate.Get("ok").Bool {
		badge, label = "bad", "NOT READY"
		warning = "<p class=\"badge bad\">" + html.EscapeString(join(gate.Get("reasons"), "; ")) + "</p>"
	}
	next := ""
	if n := progress.Get("nextTask"); n.Truthy() {
		next = "<p><strong>Next:</strong> <code>" + escape(n.Get("id")) + "</code> " + escape(n.Get("title")) + "</p>"
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"/>
<title>AIOS Plan — %s</title>
<style>
  :root { color-scheme: light dark; font-family: ui-sans-serif, system-ui, sans-serif; }
  body { max-width: 960px; margin: 2rem auto; padding: 0 1rem; line-height: 1.45; }
  h1 { font-size: 1.4rem; margin-bottom: .25rem; }
  .meta { color: #666; margin-bottom: 1rem; }
  .badge { display:inline-block; padding:.15rem .5rem; border-radius:999px; background:#eef; margin-right:.35rem; font-size:.85rem; }
  .badge.ok { background:#dcfce7; }
  .badge.bad { background:#fee2e2; }
  table { width:100%%; border-collapse: collapse; margin: 1rem 0; }
  th, td { border-bottom: 1px solid #ddd; padding: .45rem .35rem; text-align:left; vertical-align:top; }
  th { font-size: .8em; text-transform: uppercase; letter-spacing: .04em; color:#666; }
  .st-done { color: #15803d; }
  .st-blocked { color: #b91c1c; }
  .st-in_progress { color: #1d4ed8; }
  code { font-size: .9em; }
</style>
</head>
<body>
  <h1>%s</h1>
  <div class="meta">
    <span class="badge">status: %s</span>
    <span class="badge">route: %s</span>
    <span class="badge">progress: %s/%s</span>
    <span class="badge">evidence: %s</span>
    <span class="badge %s">gate: %s</span>
  </div>
  <p><strong>Objective:</strong> %s</p>
  <p><strong>Path:</strong> <code>%s</code></p>
  %s
  <h2>Tasks</h2>
  <table>
    <thead><tr><th></th><th>ID</th><th>Title</th><th>Status</th><th>Acceptance</th></tr></thead>
    <tbody>%s</tbody>
  </table>
  <h2>Evidence</h2>
  <ul>%s</ul>
  %s
</body>
</html>`, escape(v.Get("title")), escape(v.Get("title")), escape(v.Get("status")), escape(Or(v.Get("route"), "unknown")), progress.Get("tasksDone").JSString(), progress.Get("tasksTotal").JSString(), progress.Get("evidenceCount").JSString(), badge, label, escape(v.Get("objective")), escape(v.Get("relativePath")), warning, tasks, evidence, next)
}
func Injection(v Value) Value {
	if v.Nullish() || S(v.Get("status")) == "done" {
		return Of(nil)
	}
	progress := Progress(v)
	next := progress.Get("nextTask")
	nextText := "- next: (none pending)"
	if next.Truthy() {
		nextText = "- next: " + S(next.Get("id")) + " " + S(next.Get("title"))
	}
	skills := List(v.Get("skills"))
	if len(skills) > 4 {
		skills = skills[:4]
	}
	parts := []string{}
	for _, x := range skills {
		parts = append(parts, x.JSString())
	}
	return Of(strings.Join([]string{fmt.Sprintf("## AIOS active plan (v%s)", Or(v.Get("schemaVersion"), 2).JSString()), "", "- title: " + S(v.Get("title")), "- status: " + S(v.Get("status")) + " route=" + S(Or(v.Get("route"), "unknown")), "- path: " + S(v.Get("relativePath")), fmt.Sprintf("- progress: %s/%s tasks, evidence=%s", progress.Get("tasksDone").JSString(), progress.Get("tasksTotal").JSString(), progress.Get("evidenceCount").JSString()), nextText, "- skills: " + strings.Join(parts, ", "), "- Update tasks via `aios plan task <id> --status done`; attach evidence before plan done.", ""}, "\n"))
}
