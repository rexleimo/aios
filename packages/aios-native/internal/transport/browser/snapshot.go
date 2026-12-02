package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// SnapshotOptions mirrors browser_snapshot arguments.
type SnapshotOptions struct {
	Mode                     string
	IncludeAx, AxVerbose     bool
	IncludeHTML              bool
	AxMaxLines, HTMLMaxChars int
}

type axVal struct {
	Value string `json:"value"`
}

type axProperty struct {
	Name  string `json:"name"`
	Value *struct {
		Type  string `json:"type,omitempty"`
		Value any    `json:"value,omitempty"`
	} `json:"value,omitempty"`
}

type cdpAxNode struct {
	NodeID           string       `json:"nodeId"`
	Ignored          bool         `json:"ignored"`
	Role             *axVal       `json:"role,omitempty"`
	Name             *axVal       `json:"name,omitempty"`
	Properties       []axProperty `json:"properties,omitempty"`
	ChildIDs         []string     `json:"childIds,omitempty"`
	BackendDOMNodeID int          `json:"backendDOMNodeId,omitempty"`
}

// AxInteractiveItem is a concise interactive ref in an AX snapshot.
type AxInteractiveItem struct {
	UID          string `json:"uid"`
	Role         string `json:"role"`
	Name         string `json:"name"`
	URL          string `json:"url,omitempty"`
	SelectorHint string `json:"selectorHint,omitempty"`
}

// AxSnapshotModel represents the accessibility snapshot payload for browser_snapshot.
type AxSnapshotModel struct {
	Mode        string              `json:"mode"`
	MaxLines    int                 `json:"maxLines"`
	Truncated   bool                `json:"truncated"`
	Text        string              `json:"text"`
	Interactive []AxInteractiveItem `json:"interactive"`
	Error       string              `json:"error,omitempty"`
}

var (
	interactiveRoles = map[string]bool{
		"link": true, "button": true, "textbox": true, "combobox": true,
		"checkbox": true, "radio": true, "tab": true, "menuitem": true, "option": true,
	}
	alwaysIncludeAxRoles = map[string]bool{
		"RootWebArea": true, "banner": true, "navigation": true, "main": true,
		"contentinfo": true, "form": true, "region": true, "dialog": true,
		"alertdialog": true, "heading": true, "search": true,
	}
	verboseTextAxRoles = map[string]bool{
		"paragraph": true, "image": true, "list": true, "listitem": true,
		"article": true, "section": true, "StaticText": true,
	}
)

func clampText(s string, maxChars int) string {
	collapsed := strings.Join(strings.Fields(s), " ")
	if runes := []rune(collapsed); len(runes) > maxChars {
		return string(runes[:maxChars])
	}
	return collapsed
}

func escapeQuoted(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`)
}

func axText(v *axVal, collapse bool) string {
	if v == nil {
		return ""
	}
	if collapse {
		return strings.Join(strings.Fields(v.Value), " ")
	}
	return strings.TrimSpace(v.Value)
}

func readAxRole(n cdpAxNode) string { return axText(n.Role, false) }
func readAxName(n cdpAxNode) string { return axText(n.Name, true) }

func readAxProp(n cdpAxNode, names ...string) any {
	for _, prop := range n.Properties {
		if prop.Value != nil {
			for _, want := range names {
				if prop.Name == want {
					return prop.Value.Value
				}
			}
		}
	}
	return nil
}

func buildRoleSelector(role, name string) string {
	if trimmed := strings.Join(strings.Fields(name), " "); interactiveRoles[role] && trimmed != "" && len([]rune(trimmed)) <= 100 {
		return fmt.Sprintf(`role=%s[name="%s"]`, role, escapeQuoted(trimmed))
	}
	return ""
}

func formatAxLine(n cdpAxNode, uid, pageURL string) string {
	role := readAxRole(n)
	if role == "" {
		role = "unknown"
	}
	parts := []string{"uid=" + uid, role}
	if name := readAxName(n); name != "" {
		parts = append(parts, `"`+escapeQuoted(name)+`"`)
	}
	if u, ok := readAxProp(n, "url").(string); ok && u != "" {
		parts = append(parts, `url="`+escapeQuoted(u)+`"`)
	} else if role == "RootWebArea" {
		parts = append(parts, `url="`+escapeQuoted(pageURL)+`"`)
	}
	if lvl, ok := readAxProp(n, "level").(float64); ok {
		parts = append(parts, fmt.Sprintf(`level="%d"`, int(lvl)))
	}
	if hp, ok := readAxProp(n, "hasPopup", "haspopup").(string); ok && hp != "" {
		parts = append(parts, `haspopup="`+escapeQuoted(hp)+`"`)
	}
	for _, flag := range [][3]string{{"expanded", "expandable", "expanded"}, {"selected", "selectable", "selected"}} {
		if v, ok := readAxProp(n, flag[0]).(bool); ok {
			parts = append(parts, flag[1])
			if v {
				parts = append(parts, flag[2])
			}
		}
	}
	return strings.Join(parts, " ")
}

func findAxRoot(nodes []cdpAxNode, parentByID map[string]string) *cdpAxNode {
	var fallback *cdpAxNode
	for i := range nodes {
		if nodes[i].Ignored {
			continue
		}
		if readAxRole(nodes[i]) == "RootWebArea" {
			return &nodes[i]
		}
		if fallback == nil && parentByID[nodes[i].NodeID] == "" {
			fallback = &nodes[i]
		}
	}
	return fallback
}

func buildAxSnapshot(title, pageURL string, nodes []cdpAxNode, maxLines int, verbose bool) AxSnapshotModel {
	if maxLines < 0 {
		maxLines = 0
	}
	model := AxSnapshotModel{Mode: "ax-v1", MaxLines: maxLines, Interactive: []AxInteractiveItem{}}
	if maxLines == 0 || len(nodes) == 0 {
		return model
	}
	nodeByID, parentByID := make(map[string]cdpAxNode, len(nodes)), make(map[string]string, len(nodes))
	for _, n := range nodes {
		if n.NodeID != "" {
			nodeByID[n.NodeID] = n
		}
		for _, cid := range n.ChildIDs {
			if _, exists := parentByID[cid]; !exists {
				parentByID[cid] = n.NodeID
			}
		}
	}
	root := findAxRoot(nodes, parentByID)
	if root == nil {
		return model
	}
	isInteresting := func(n cdpAxNode) bool {
		role := readAxRole(n)
		if n.Ignored || role == "" {
			return false
		}
		if alwaysIncludeAxRoles[role] || interactiveRoles[role] {
			return true
		}
		if f, ok := readAxProp(n, "focusable").(bool); ok && f {
			return true
		}
		if _, ok := readAxProp(n, "url").(string); ok {
			return true
		}
		if role == "StaticText" {
			if verbose {
				return true
			}
			pRole := readAxRole(nodeByID[parentByID[n.NodeID]])
			return readAxName(n) != "" && (pRole == "link" || pRole == "button" || pRole == "heading" || pRole == "tab")
		}
		return verbose && verboseTextAxRoles[role] && readAxName(n) != ""
	}
	included := map[string]bool{root.NodeID: true}
	for _, n := range nodes {
		if isInteresting(n) {
			for cur := n.NodeID; cur != "" && !included[cur]; cur = parentByID[cur] {
				included[cur] = true
			}
		}
	}
	type frame struct {
		id    string
		depth int
	}
	stack, visited, lines := []frame{{id: root.NodeID}}, map[string]bool{}, []string{}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[cur.id] || !included[cur.id] {
			continue
		}
		visited[cur.id] = true
		n, ok := nodeByID[cur.id]
		if !ok {
			continue
		}
		childDepth := cur.depth
		if !n.Ignored {
			if len(lines) >= maxLines {
				model.Truncated = true
				break
			}
			uid := "n" + n.NodeID
			if n.BackendDOMNodeID != 0 {
				uid = fmt.Sprintf("b%d", n.BackendDOMNodeID)
			}
			lines = append(lines, strings.Repeat("  ", cur.depth)+formatAxLine(n, uid, pageURL))
			if role, name := readAxRole(n), readAxName(n); interactiveRoles[role] && name != "" {
				u, _ := readAxProp(n, "url").(string)
				model.Interactive = append(model.Interactive, AxInteractiveItem{
					UID: uid, Role: role, Name: clampText(name, 120), URL: u, SelectorHint: buildRoleSelector(role, name),
				})
			}
			childDepth = cur.depth + 1
		}
		for i := len(n.ChildIDs) - 1; i >= 0; i-- {
			if included[n.ChildIDs[i]] {
				stack = append(stack, frame{id: n.ChildIDs[i], depth: childDepth})
			}
		}
	}
	totals, seen := map[string]int{}, map[string]int{}
	for _, item := range model.Interactive {
		totals[item.Role+"\x00"+item.Name]++
	}
	for i := range model.Interactive {
		key := model.Interactive[i].Role + "\x00" + model.Interactive[i].Name
		if model.Interactive[i].SelectorHint == "" || totals[key] <= 1 {
			continue
		}
		model.Interactive[i].SelectorHint = fmt.Sprintf("%s >> nth=%d", model.Interactive[i].SelectorHint, seen[key])
		seen[key]++
	}
	header := fmt.Sprintf("# AX Snapshot (ax-v1)\n# title: %s\n# url: %s\n", escapeQuoted(title), escapeQuoted(pageURL))
	model.Text = strings.TrimSpace(header + strings.Join(lines, "\n"))
	return model
}

func collectAxSnapshot(ctx context.Context, sess *Session, sessionID, title, pageURL string, maxLines int, verbose bool) AxSnapshotModel {
	if maxLines <= 0 {
		return buildAxSnapshot(title, pageURL, nil, 0, verbose)
	}
	_, _ = sess.Command(ctx, sessionID, "Accessibility.enable", nil)
	raw, err := sess.Command(ctx, sessionID, "Accessibility.getFullAXTree", nil)
	var resp struct {
		Nodes []cdpAxNode `json:"nodes"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &resp)
	}
	if err != nil {
		return AxSnapshotModel{Mode: "ax-v1", MaxLines: maxLines, Interactive: []AxInteractiveItem{}, Error: err.Error()}
	}
	return buildAxSnapshot(title, pageURL, resp.Nodes, maxLines, verbose)
}

const hybridLayoutJS = `(() => {
	const vw = Math.round(window.innerWidth || 0), vh = Math.round(window.innerHeight || 0);
	const norm = (v, n) => String(v || '').replace(/\s+/g, ' ').trim().slice(0, n);
	const vis = (el) => { const r = el.getBoundingClientRect(), st = window.getComputedStyle(el); return st.display !== 'none' && st.visibility !== 'hidden' && parseFloat(st.opacity || '1') > 0 && r.width >= 4 && r.height >= 4; };
	const roleOf = (el) => {
		const r = el.getAttribute('role'); if (r) return r;
		const t = el.tagName.toLowerCase();
		if (t === 'a') return 'link'; if (t === 'button') return 'button'; if (t === 'textarea') return 'textbox'; if (t === 'select') return 'combobox';
		if (t === 'input') { const tp = (el.getAttribute('type') || 'text').toLowerCase(); return ['submit','button','reset'].includes(tp) ? 'button' : (tp === 'checkbox' ? 'checkbox' : (tp === 'radio' ? 'radio' : 'textbox')); }
		return t;
	};
	const hintOf = (el) => {
		const t = el.tagName.toLowerCase();
		if (el.id) return '#' + norm(el.id, 60);
		for (const attr of ['data-testid', 'name', 'aria-label']) { const v = norm(el.getAttribute(attr), 60); if (v) return (attr === 'data-testid' ? '' : t) + '[' + attr + '="' + v + '"]'; }
		return t;
	};
	const els = Array.from(document.querySelectorAll('button,a[href],input,textarea,select,[role="button"],[role="link"],[role="textbox"],[role="tab"],[contenteditable="true"]')).filter(vis).slice(0, 40).map((el) => {
		const r = el.getBoundingClientRect(), role = roleOf(el), tag = el.tagName.toLowerCase();
		return { role, tag, text: norm(el.innerText || el.getAttribute('aria-label') || el.value || el.getAttribute('placeholder'), 120), selectorHint: hintOf(el), clickable: ['button','link','tab','checkbox','radio'].includes(role) || tag === 'button' || tag === 'a', x: Math.round(r.x), y: Math.round(r.y), width: Math.round(r.width), height: Math.round(r.height), region: r.y <= Math.max(80, vh * 0.14) ? 'header' : 'main' };
	});
	const blocks = Array.from(document.querySelectorAll('h1,h2,h3,p,li,article,section,main,[role="heading"]')).filter(vis).slice(0, 20).map((el) => {
		const r = el.getBoundingClientRect();
		return { text: norm(el.innerText, 200), x: Math.round(r.x), y: Math.round(r.y), width: Math.round(r.width), height: Math.round(r.height), region: 'main' };
	}).filter((b) => b.text.length >= 12);
	const modals = Array.from(document.querySelectorAll('dialog,[role="dialog"],[aria-modal="true"]')).filter(vis).length, canvases = document.querySelectorAll('canvas').length, images = document.images.length;
	return {
		pageSummary: { title: String(document.title || ''), url: String(window.location.href || ''), pageType: modals > 0 ? 'dialog' : 'content', viewport: { width: vw, height: vh }, stats: { imageCount: images, canvasCount: canvases, modalCount: modals, textNodeCount: blocks.length, interactiveCount: els.length }, textSample: norm((document.body && document.body.innerText) || '', 600) },
		regions: [{ name: 'main', bbox: { x: 0, y: 0, width: vw, height: vh }, itemCount: els.length + blocks.length, sampleText: blocks.slice(0, 3).map((b) => b.text) }],
		elements: els, textBlocks: blocks,
		visualHints: { hasModal: modals > 0, hasCanvas: canvases > 0, hasLargeMedia: images >= 4, needsVisualFallback: canvases > 0, reason: canvases > 0 ? 'canvas-detected' : 'layout-data-sufficient' }
	};
})()`

// Snapshot collects hybrid layout and/or accessibility tree snapshots plus auth/challenge signals.
func Snapshot(ctx context.Context, sess *Session, profile string, opts SnapshotOptions) (map[string]any, error) {
	tab, err := sess.RequireActiveTab()
	if err != nil {
		return nil, err
	}
	mode := opts.Mode
	if mode == "" {
		mode = "hybrid"
	}
	axMaxLines, htmlMaxChars := opts.AxMaxLines, opts.HTMLMaxChars
	if axMaxLines == 0 {
		axMaxLines = 350
	}
	if htmlMaxChars <= 0 {
		htmlMaxChars = 1500
	}
	probe := probePageSignals(ctx, sess, tab)
	auth, challenge := evaluateAuth(probe), evaluateChallenge(probe)
	title, pageURL := probe.Title, probe.URL
	out := map[string]any{
		"success": true, "title": title, "url": pageURL, "profile": profile, "pacingDelayMs": 0,
		"auth": auth, "challenge": challenge,
		"requiresHumanAction": auth.RequiresHumanLogin || challenge.RequiresHumanVerification,
	}
	var axSnap *AxSnapshotModel
	if opts.IncludeAx || mode == "ax" {
		snap := collectAxSnapshot(ctx, sess, tab.sessionID, title, pageURL, axMaxLines, opts.AxVerbose)
		axSnap = &snap
	}
	if opts.IncludeHTML {
		htmlStr := ""
		if val, evalErr := sess.Eval(ctx, tab.sessionID, `String(document.documentElement ? document.documentElement.outerHTML : '')`); evalErr == nil && json.Unmarshal(val, &htmlStr) == nil {
			if runes := []rune(htmlStr); len(runes) > htmlMaxChars {
				htmlStr = string(runes[:htmlMaxChars])
			}
		}
		out["htmlPreview"] = htmlStr
		if htmlStr != "" {
			out["html"] = htmlStr
		}
	}
	if mode == "ax" {
		out["layoutMode"], out["axSnapshot"] = "ax-v1", axSnap
		return out, nil
	}
	layout := map[string]any{
		"pageSummary": map[string]any{
			"title": title, "url": pageURL, "pageType": "content",
			"viewport":   map[string]int{"width": 0, "height": 0},
			"stats":      map[string]int{"imageCount": 0, "canvasCount": 0, "modalCount": 0, "textNodeCount": 0, "interactiveCount": 0},
			"textSample": clampText(probe.TextSample, 600),
		},
		"regions": []any{}, "elements": []any{}, "textBlocks": []any{},
		"visualHints": map[string]any{"hasModal": false, "hasCanvas": false, "hasLargeMedia": false, "needsVisualFallback": false, "reason": "layout-data-sufficient"},
	}
	if val, evalErr := sess.Eval(ctx, tab.sessionID, hybridLayoutJS); evalErr == nil && len(val) > 0 {
		var parsed map[string]any
		if json.Unmarshal(val, &parsed) == nil && parsed != nil {
			layout = parsed
		}
	}
	out["layoutMode"], out["pageSummary"], out["regions"] = "hybrid-v1", layout["pageSummary"], layout["regions"]
	out["elements"], out["textBlocks"], out["visualHints"], out["layout"] = layout["elements"], layout["textBlocks"], layout["visualHints"], layout
	if axSnap != nil {
		out["axSnapshot"] = axSnap
	}
	return out, nil
}
