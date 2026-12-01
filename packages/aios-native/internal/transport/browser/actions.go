package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// resolveElementHelperJS resolves CSS selectors or `role=<role>[name="<name>"]` (with optional `>> nth=N`).
const resolveElementHelperJS = `
function __aiosResolveElement(selector) {
  let sel = String(selector || '').trim(), nth = 0;
  const nthM = /\s*>>\s*nth=(\d+)\s*$/i.exec(sel);
  if (nthM) { nth = Number.parseInt(nthM[1], 10) || 0; sel = sel.slice(0, nthM.index).trim(); }
  const roleM = /^role=([a-zA-Z0-9_-]+)\[name="((?:\\.|[^"])*)"\]$/i.exec(sel);
  if (roleM) {
    const wantRole = roleM[1].toLowerCase(), wantName = roleM[2].replace(/\\"/g, '"').replace(/\\\\/g, '\\').trim();
    const matches = Array.from(document.querySelectorAll('a[href],button,input,textarea,select,[role],[tabindex]')).filter((el) => {
      let role = (el.getAttribute('role') || '').toLowerCase();
      const tag = el.tagName.toLowerCase();
      if (!role) {
        if (tag === 'a') role = 'link'; else if (tag === 'button') role = 'button';
        else if (tag === 'textarea') role = 'textbox'; else if (tag === 'select') role = 'combobox';
        else if (tag === 'input') {
          const t = (el.getAttribute('type') || 'text').toLowerCase();
          role = ['submit','button','reset'].includes(t) ? 'button' : (t === 'checkbox' ? 'checkbox' : (t === 'radio' ? 'radio' : 'textbox'));
        }
      }
      if (role !== wantRole) return false;
      const text = String(el.innerText || el.getAttribute('aria-label') || el.value || el.getAttribute('placeholder') || '').replace(/\s+/g, ' ').trim();
      return text === wantName;
    });
    return matches[nth] || null;
  }
  return document.querySelectorAll(sel)[nth] || null;
}`

// Click scrolls selector into view and dispatches CDP mouse events.
func Click(ctx context.Context, sess *Session, profile, selector string, double bool) (map[string]any, error) {
	if strings.TrimSpace(selector) == "" {
		return nil, errors.New("browser_click requires selector")
	}
	tab, err := sess.RequireActiveTab()
	if err != nil {
		return nil, err
	}
	selJSON, _ := json.Marshal(selector)
	expr := fmt.Sprintf(`(() => {%s
		const el = __aiosResolveElement(%s);
		if (!el) return { found: false };
		if (typeof el.scrollIntoView === 'function') el.scrollIntoView({ block: 'center', inline: 'center' });
		const r = el.getBoundingClientRect();
		return { found: true, x: r.left + r.width / 2, y: r.top + r.height / 2 };
	})()`, resolveElementHelperJS, string(selJSON))

	val, err := sess.Eval(ctx, tab.sessionID, expr)
	if err != nil {
		return nil, err
	}
	var loc struct {
		Found bool    `json:"found"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
	}
	if err := json.Unmarshal(val, &loc); err != nil || !loc.Found {
		return nil, fmt.Errorf("element not found for selector: %s", selector)
	}
	_, _ = sess.Command(ctx, tab.sessionID, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": loc.X, "y": loc.Y})
	clicks := 1
	if double {
		clicks = 2
	}
	for i := 1; i <= clicks; i++ {
		for _, typ := range []string{"mousePressed", "mouseReleased"} {
			if _, err := sess.Command(ctx, tab.sessionID, "Input.dispatchMouseEvent", map[string]any{
				"type": typ, "x": loc.X, "y": loc.Y, "button": "left", "clickCount": i,
			}); err != nil {
				return nil, err
			}
		}
	}
	action := "click"
	if double {
		action = "double-click"
	}
	return map[string]any{"success": true, "selector": selector, "action": action, "profile": profile, "pacingDelayMs": 0}, nil
}

// Type focuses selector, clears existing content, and inserts text via CDP Input.insertText.
func Type(ctx context.Context, sess *Session, profile, selector, text string) (map[string]any, error) {
	if strings.TrimSpace(selector) == "" {
		return nil, errors.New("browser_type requires selector")
	}
	tab, err := sess.RequireActiveTab()
	if err != nil {
		return nil, err
	}
	selJSON, _ := json.Marshal(selector)
	expr := fmt.Sprintf(`(() => {%s
		const el = __aiosResolveElement(%s);
		if (!el) return { found: false };
		if (typeof el.scrollIntoView === 'function') el.scrollIntoView({ block: 'center', inline: 'center' });
		el.focus();
		if ('value' in el && typeof el.value === 'string') { el.value = ''; el.dispatchEvent(new Event('input', { bubbles: true })); }
		else if (el.isContentEditable) { el.textContent = ''; }
		return { found: true };
	})()`, resolveElementHelperJS, string(selJSON))

	val, err := sess.Eval(ctx, tab.sessionID, expr)
	if err != nil {
		return nil, err
	}
	var res struct {
		Found bool `json:"found"`
	}
	if err := json.Unmarshal(val, &res); err != nil || !res.Found {
		return nil, fmt.Errorf("element not found for selector: %s", selector)
	}
	if _, err := sess.Command(ctx, tab.sessionID, "Input.insertText", map[string]any{"text": text}); err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "selector": selector, "textLength": len([]rune(text)), "profile": profile, "pacingDelayMs": 0}, nil
}

// SetInputFiles attaches local files to a file input element using CDP DOM.setFileInputFiles.
func SetInputFiles(ctx context.Context, sess *Session, profile, selector string, files []string) (map[string]any, error) {
	if strings.TrimSpace(selector) == "" {
		return nil, errors.New("browser_set_input_files requires selector")
	}
	if len(files) == 0 {
		return nil, errors.New("browser_set_input_files requires a non-empty files array")
	}
	tab, err := sess.RequireActiveTab()
	if err != nil {
		return nil, err
	}
	docRaw, err := sess.Command(ctx, tab.sessionID, "DOM.getDocument", map[string]any{"depth": 1})
	if err != nil {
		return nil, err
	}
	var doc struct {
		Root struct {
			NodeID int `json:"nodeId"`
		} `json:"root"`
	}
	if err := json.Unmarshal(docRaw, &doc); err != nil || doc.Root.NodeID == 0 {
		return nil, errors.New("DOM.getDocument returned invalid root nodeId")
	}
	qRaw, err := sess.Command(ctx, tab.sessionID, "DOM.querySelector", map[string]any{"nodeId": doc.Root.NodeID, "selector": selector})
	if err != nil {
		return nil, err
	}
	var q struct {
		NodeID int `json:"nodeId"`
	}
	if err := json.Unmarshal(qRaw, &q); err != nil || q.NodeID == 0 {
		return nil, fmt.Errorf("file input not found for selector: %s", selector)
	}
	resolved := make([]string, 0, len(files))
	for _, f := range files {
		if abs, absErr := filepath.Abs(f); absErr == nil {
			resolved = append(resolved, abs)
		} else {
			resolved = append(resolved, f)
		}
	}
	if _, err := sess.Command(ctx, tab.sessionID, "DOM.setFileInputFiles", map[string]any{"nodeId": q.NodeID, "files": resolved}); err != nil {
		return nil, err
	}
	return map[string]any{"success": true, "selector": selector, "fileCount": len(files), "profile": profile, "pacingDelayMs": 0}, nil
}

// ScreenshotOptions mirrors browser_screenshot arguments.
type ScreenshotOptions struct {
	FullPage      bool
	Profile       string
	FilePath      string
	Selector      string
	RedactPII     *bool
	PrivacyPreset string
}

// PrivacyOverlayResult matches mcp-server/src/browser/capture/privacy-overlay.ts.
type PrivacyOverlayResult struct {
	Applied         bool     `json:"applied"`
	Preset          string   `json:"preset"`
	NodesRedacted   int      `json:"nodesRedacted"`
	ElementsBlurred int      `json:"elementsBlurred"`
	PatternsApplied []string `json:"patternsApplied"`
}

func applyPrivacyOverlay(ctx context.Context, sess *Session, sessionID, preset string) PrivacyOverlayResult {
	switch preset {
	case "gmail", "wordpress-admin", "generic":
	default:
		preset = "generic"
	}
	redactMap := map[string][]string{
		"generic":         {`input[type="password"]`, `input[name*="ssn" i]`, `input[name*="credit" i]`, `input[name*="card" i]`, `[data-pii]`, `[aria-label*="security code" i]`},
		"gmail":           {`[email]`, `.gd`, `.gD`, `.go`, `[role="heading"]`, `a[aria-label*="Google Account" i]`, `input[people-kit-id]`},
		"wordpress-admin": {`td.column-author`, `td.column-email`, `td.column-username`, `#wp-admin-bar-my-account`, `.wp-profile-row`},
	}
	blurMap := map[string][]string{
		"generic":         {`input[type="password"]`, `[data-pii-blur]`},
		"gmail":           {`img[aria-label*="Account" i]`, `img.lllRwe`},
		"wordpress-admin": {`img.avatar`},
	}
	rJSON, _ := json.Marshal(redactMap[preset])
	bJSON, _ := json.Marshal(blurMap[preset])
	expr := fmt.Sprintf(`(() => {
		const rSel = %s, bSel = %s;
		const pats = [
			{ re: /[a-zA-Z0-9._%%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,24}/g, rep: '[REDACTED:email]' },
			{ re: /\b\d{3}-\d{2}-\d{4}\b/g, rep: '[REDACTED:ssn]' },
			{ re: /\b(?:\d[ -]*?){13,19}\b/g, rep: '[REDACTED:card]' },
			{ re: /(?:\+\d{1,3}[\s.-]?(?:\(?\d{1,4}\)?[\s.-]?){0,3}\d{4,6})|(?:(?:\(?\d{2,4}\)?[\s.-]){1,3}\d{4,6})/g, rep: '[REDACTED:phone]' }
		];
		let nodesRedacted = 0, elementsBlurred = 0;
		for (const s of rSel) { try { document.querySelectorAll(s).forEach((el) => { if (el.textContent && el.textContent.trim()) { el.textContent = '██████'; nodesRedacted++; } }); } catch {} }
		if (document.body) {
			const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
			let n;
			while ((n = w.nextNode())) {
				const t = n.parentElement ? n.parentElement.tagName : '';
				if (t === 'SCRIPT' || t === 'STYLE' || t === 'TEMPLATE' || t === 'NOSCRIPT') continue;
				let v = n.nodeValue || '', next = v;
				for (const p of pats) next = next.replace(p.re, p.rep);
				if (next !== v) { n.nodeValue = next; nodesRedacted++; }
			}
		}
		for (const s of bSel) { try { document.querySelectorAll(s).forEach((el) => { el.style.filter = 'blur(8px) brightness(0.85)'; elementsBlurred++; }); } catch {} }
		return { nodesRedacted, elementsBlurred };
	})()`, string(rJSON), string(bJSON))

	res := PrivacyOverlayResult{Applied: true, Preset: preset, PatternsApplied: []string{"email", "ssn", "credit-card", "phone"}}
	if val, err := sess.Eval(ctx, sessionID, expr); err == nil {
		var stats struct {
			NodesRedacted   int `json:"nodesRedacted"`
			ElementsBlurred int `json:"elementsBlurred"`
		}
		if json.Unmarshal(val, &stats) == nil {
			res.NodesRedacted, res.ElementsBlurred = stats.NodesRedacted, stats.ElementsBlurred
		}
	}
	return res
}

// Screenshot captures a PNG screenshot via CDP Page.captureScreenshot.
func Screenshot(ctx context.Context, sess *Session, opts ScreenshotOptions) (map[string]any, error) {
	tab, err := sess.RequireActiveTab()
	if err != nil {
		return nil, err
	}
	redact := opts.RedactPII == nil || *opts.RedactPII
	preset := opts.PrivacyPreset
	if preset == "" {
		preset = "generic"
	}
	privacy := PrivacyOverlayResult{Applied: false, Preset: preset, PatternsApplied: []string{}}
	if redact {
		privacy = applyPrivacyOverlay(ctx, sess, tab.sessionID, preset)
	}
	params := map[string]any{"format": "png"}
	if opts.FullPage && strings.TrimSpace(opts.Selector) == "" {
		params["captureBeyondViewport"] = true
	}
	if strings.TrimSpace(opts.Selector) != "" {
		selJSON, _ := json.Marshal(opts.Selector)
		expr := fmt.Sprintf(`(() => {%s
			const el = __aiosResolveElement(%s);
			if (!el) return { found: false };
			const r = el.getBoundingClientRect();
			return { found: true, x: r.x, y: r.y, width: r.width, height: r.height };
		})()`, resolveElementHelperJS, string(selJSON))
		val, evalErr := sess.Eval(ctx, tab.sessionID, expr)
		if evalErr != nil {
			return nil, evalErr
		}
		var box struct {
			Found  bool    `json:"found"`
			X      float64 `json:"x"`
			Y      float64 `json:"y"`
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		}
		if json.Unmarshal(val, &box) != nil || !box.Found {
			return nil, fmt.Errorf("element not found for screenshot selector: %s", opts.Selector)
		}
		params["clip"] = map[string]any{"x": box.X, "y": box.Y, "width": box.Width, "height": box.Height, "scale": 1}
	}
	raw, err := sess.Command(ctx, tab.sessionID, "Page.captureScreenshot", params)
	if err != nil {
		return nil, err
	}
	var shot struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(raw, &shot); err != nil || shot.Data == "" {
		return nil, errors.New("Page.captureScreenshot returned empty image data")
	}
	out := map[string]any{"success": true, "image": shot.Data, "fullPage": opts.FullPage, "profile": opts.Profile, "privacy": privacy}
	if opts.Selector != "" {
		out["selector"] = opts.Selector
	}
	if strings.TrimSpace(opts.FilePath) != "" {
		decoded, decErr := base64.StdEncoding.DecodeString(shot.Data)
		if decErr != nil {
			return nil, fmt.Errorf("decode screenshot base64: %w", decErr)
		}
		absPath := opts.FilePath
		if !filepath.IsAbs(absPath) {
			if wd, wdErr := os.Getwd(); wdErr == nil {
				absPath = filepath.Join(wd, absPath)
			}
		}
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(absPath, decoded, 0o644); err != nil {
			return nil, err
		}
		out["savedTo"] = absPath
	}
	return out, nil
}
