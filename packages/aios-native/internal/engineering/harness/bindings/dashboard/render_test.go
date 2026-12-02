package dashboard_test

import (
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings/dashboard"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func parseFixture(t *testing.T, raw string) p.Value {
	t.Helper()
	value, err := p.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse dashboard fixture: %v", err)
	}
	return value
}

func TestDashboardRenderEscapingRunesAndEmptyFallbacks(t *testing.T) {
	data := parseFixture(t, `{
		"generatedAt": "2026-12-01T00:00:00Z <script>",
		"sessions": [
			{
				"sessionId": "sess-&1",
				"objective": "Fix <tag> & \"quotes\"",
				"status": "running",
				"provider": "codex",
				"iterationCount": 3,
				"lastOutcome": "ok",
				"lastFailureClass": null,
				"pacing": {"lastDecision": {"action": "continue"}, "cadenceClass": "steady"}
			},
			{
				"sessionId": "sess-2",
				"status": "idle",
				"provider": "pi",
				"iterationCount": 0
			}
		],
		"rex": {
			"workItems": [{"id": "wi-1"}, {"id": "wi-2"}],
			"settlements": [
				{
					"settledAt": "2026-12-01T00:01:00Z",
					"workflowActivationId": "act-<1>",
					"turnKey": {"iteration": 2},
					"decision": "advance",
					"reason": "tests & lint \"green\"",
					"outcome": "done",
					"effectRef": "012345678901234567😀9999"
				}
			]
		},
		"dream": {
			"proposalCount": 4,
			"byStatus": {"pending<1>": 3, "approved": 1}
		},
		"probes": [
			{"host": "codex", "status": "ok", "detail": "v2.0 <ready>"}
		]
	}`)

	html := dashboard.Render(data)

	for _, want := range []string{
		"<!DOCTYPE html>",
		"generated 2026-12-01T00:00:00Z &lt;script&gt;",
		"<h2>Solo Runs (2)</h2>",
		"<td>sess-&amp;1</td>",
		"<td>Fix &lt;tag&gt; &amp; &quot;quotes&quot;</td>",
		"<td>continue / steady</td>",
		"<td>—</td>",
		"<h2>Turn Settlements (rex, tail 1)</h2>",
		"<td>act-&lt;1&gt;</td>",
		"<td>advance (tests &amp; lint &quot;green&quot;)</td>",
		"<code>012345678901234567😀9…</code>",
		"rex work items: 2 · dream proposals: 4 (pending&lt;1&gt;: 3, approved: 1)",
		"<td>v2.0 &lt;ready&gt;</td>",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing expected dashboard fragment %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, "<tag>") || strings.Contains(html, "<ready>") {
		t.Fatalf("unescaped HTML tag leaked into dashboard output:\n%s", html)
	}
}

func TestDashboardRenderMinimalEmptyState(t *testing.T) {
	data := parseFixture(t, `{"generatedAt": "now", "sessions": [], "rex": {"workItems": [], "settlements": []}, "dream": {"proposalCount": 0, "byStatus": {}}, "probes": []}`)
	html := dashboard.Render(data)
	for _, want := range []string{
		"<h2>Solo Runs (0)</h2>",
		"<h2>Turn Settlements (rex, tail 0)</h2>",
		"rex work items: 0 · dream proposals: 0 (none)",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing empty-state fragment %q", want)
		}
	}
}
