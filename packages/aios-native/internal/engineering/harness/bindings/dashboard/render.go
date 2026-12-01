package dashboard

import (
	"strconv"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func escape(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(value)
}
func str(value j.Value) string {
	if value.Nullish() {
		return ""
	}
	return escape(value.JSString())
}
func fallback(value j.Value) string { return str(j.First(value, j.Str(""))) }

// Render retains the existing static document, including source escaping and
// UTF-16 effectRef truncation. Rendering is presentation, never authority.
func Render(data j.Value) string {
	sessionRows := []string{}
	for _, session := range data.Get("sessions").Items {
		pacing := "—"
		if value := session.Get("pacing"); value.Truthy() {
			pacing = str(j.First(value.Get("lastDecision").Get("action"), j.Str("-"))) + " / " + str(j.First(value.Get("cadenceClass"), j.Str("-")))
		}
		sessionRows = append(sessionRows, "\n      <tr>\n        <td>"+str(session.Get("sessionId"))+"</td>\n        <td>"+fallback(session.Get("objective"))+"</td>\n        <td>"+str(session.Get("status"))+"</td>\n        <td>"+str(session.Get("provider"))+"</td>\n        <td>"+escape(session.Get("iterationCount").JSString())+"</td>\n        <td>"+fallback(session.Get("lastOutcome"))+"</td>\n        <td>"+fallback(session.Get("lastFailureClass"))+"</td>\n        <td>"+pacing+"</td>\n      </tr>")
	}
	settlementRows := []string{}
	settlements := data.Get("rex").Get("settlements").Items
	for _, row := range settlements {
		effect := text16.Units(j.First(row.Get("effectRef"), j.Str("")).JSString())
		decision := fallback(row.Get("decision"))
		if row.Get("reason").Truthy() {
			decision += " (" + str(row.Get("reason")) + ")"
		}
		settlementRows = append(settlementRows, "\n      <tr>\n        <td>"+fallback(row.Get("settledAt"))+"</td>\n        <td>"+fallback(row.Get("workflowActivationId"))+"</td>\n        <td>"+str(j.Coalesce(row.Get("turnKey").Get("iteration"), j.Str("")))+"</td>\n        <td>"+decision+"</td>\n        <td>"+fallback(row.Get("outcome"))+"</td>\n        <td><code>"+escape(text16.FromUnits(effect[:min(20, len(effect))]))+"…</code></td>\n      </tr>")
	}
	probeRows := []string{}
	for _, probe := range data.Get("probes").Items {
		probeRows = append(probeRows, "\n      <tr>\n        <td>"+str(probe.Get("host"))+"</td>\n        <td>"+str(probe.Get("status"))+"</td>\n        <td>"+str(probe.Get("detail"))+"</td>\n      </tr>")
	}
	dream := data.Get("dream")
	dreamParts := []string{}
	for _, key := range dream.Get("byStatus").Keys() {
		dreamParts = append(dreamParts, escape(key)+": "+dream.Get("byStatus").Get(key).JSString())
	}
	dreamSummary := strings.Join(dreamParts, ", ")
	if dreamSummary == "" {
		dreamSummary = "none"
	}
	return strings.NewReplacer("[[generatedAt]]", str(data.Get("generatedAt")), "[[sessionCount]]", strconv.Itoa(len(sessionRows)), "[[sessionRows]]", strings.Join(sessionRows, "\n"), "[[settlementCount]]", strconv.Itoa(len(settlements)), "[[settlementRows]]", strings.Join(settlementRows, "\n"), "[[workItemCount]]", strconv.Itoa(len(data.Get("rex").Get("workItems").Items)), "[[proposalCount]]", dream.Get("proposalCount").JSString(), "[[dreamSummary]]", dreamSummary, "[[probeRows]]", strings.Join(probeRows, "\n")).Replace(document)
}

const document = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>AIOS Harness Dashboard (read-only)</title>
<style>
  body { font-family: -apple-system, "Segoe UI", sans-serif; margin: 2rem; color: #1c1c1e; }
  h1 { font-size: 1.4rem; } h2 { font-size: 1.1rem; margin-top: 2rem; }
  table { border-collapse: collapse; width: 100%; margin-top: .5rem; }
  th, td { border: 1px solid #d1d1d6; padding: .35rem .6rem; text-align: left; font-size: .85rem; }
  th { background: #f2f2f7; }
  code { font-size: .8rem; }
  .meta { color: #8e8e93; font-size: .8rem; }
</style>
</head>
<body>
<h1>AIOS Harness Dashboard</h1>
<p class="meta">read-only projection · generated [[generatedAt]] · no server, no state writes</p>

<h2>Solo Runs ([[sessionCount]])</h2>
<table>
  <tr><th>Session</th><th>Objective</th><th>Status</th><th>Provider</th><th>Iterations</th><th>Last outcome</th><th>Failure class</th><th>Pacing (decision / cadence)</th></tr>
  [[sessionRows]]
</table>

<h2>Turn Settlements (rex, tail [[settlementCount]])</h2>
<table>
  <tr><th>Settled at</th><th>Activation</th><th>Iter</th><th>Decision</th><th>Outcome</th><th>effectRef</th></tr>
  [[settlementRows]]
</table>
<p class="meta">rex work items: [[workItemCount]] · dream proposals: [[proposalCount]] ([[dreamSummary]])</p>

<h2>Host Probes</h2>
<table>
  <tr><th>Host</th><th>Status</th><th>Detail</th></tr>
  [[probeRows]]
</table>
</body>
</html>
`
