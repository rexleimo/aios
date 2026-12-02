package browser

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"runtime"
	"strings"
)

// AuthCheckResult reports the browser_auth_check result schema.
type AuthCheckResult struct {
	RequiresHumanLogin bool     `json:"requiresHumanLogin"`
	Reason             string   `json:"reason"`
	Signals            []string `json:"signals"`
	Host               string   `json:"host"`
	URL                string   `json:"url"`
	Title              string   `json:"title"`
	HumanActionHint    string   `json:"humanActionHint,omitempty"`
}

// ChallengeCheckResult reports the browser_challenge_check result schema.
type ChallengeCheckResult struct {
	ChallengeDetected         bool     `json:"challengeDetected"`
	ChallengeType             string   `json:"challengeType"`
	Reason                    string   `json:"reason"`
	Signals                   []string `json:"signals"`
	Host                      string   `json:"host"`
	URL                       string   `json:"url"`
	Title                     string   `json:"title"`
	RequiresHumanVerification bool     `json:"requiresHumanVerification"`
	HumanActionHint           string   `json:"humanActionHint,omitempty"`
	RecommendedPath           string   `json:"recommendedPath"`
}

var (
	authURLRe          = regexp.MustCompile(`(?i)accounts\.google\.com|/(signin|login|checkpoint|challenge|oauth|auth)|passport`)
	authTextHighRe     = regexp.MustCompile(`(?i)continue with google|login to|two-factor|2fa|\bpassword\b|验证码|请先登录|扫码登录|密码`)
	authTextLowRe      = regexp.MustCompile(`(?i)sign in|log in|登录|账号`)
	challengeCFURLRe   = regexp.MustCompile(`(?i)/cdn-cgi/(challenge-platform|l/chk_jschl)`)
	challengeGoogURLRe = regexp.MustCompile(`(?i)google\.[^/]+/sorry/`)
	challengeCFTextRe  = regexp.MustCompile(`(?i)just a moment|checking your browser before accessing|ddos protection by cloudflare|please stand by, while we are checking your browser|attention required|please unblock challenges\.cloudflare\.com`)
	challengeGoogTxtRe = regexp.MustCompile(`(?i)our systems have detected unusual traffic|this browser or app may not be secure|couldn['’]t sign you in|verify it['’]s you`)
	challengeCapTextRe = regexp.MustCompile(`(?i)i['’]?m not a robot|\b(captcha|recaptcha|hcaptcha|turnstile)\b`)
)

type pageSignalProbe struct {
	URL                string   `json:"url"`
	Title              string   `json:"title"`
	TextSample         string   `json:"textSample"`
	AuthSelectors      []string `json:"authSelectors"`
	ChallengeSelectors []string `json:"challengeSelectors"`
}

const pageSignalProbeJS = `(() => {
	const authSel = ['input[type="password"]','input[type="email"]','input[name*="password" i]','input[name*="email" i]','input[autocomplete="current-password"]','form[action*="login" i]','form[action*="signin" i]'];
	const chalSel = ['iframe[src*="challenges.cloudflare.com" i]','iframe[src*="recaptcha" i]','iframe[src*="hcaptcha" i]','.cf-turnstile','[class*="cf-turnstile" i]','[id*="cf-chl" i]','[data-sitekey][data-callback]'];
	const matchAll = (list) => list.filter((s) => { try { return Boolean(document.querySelector(s)); } catch { return false; } });
	return {
		url: String(window.location.href || ''),
		title: String(document.title || ''),
		textSample: String((document.body && document.body.innerText) || '').slice(0, 8000),
		authSelectors: matchAll(authSel),
		challengeSelectors: matchAll(chalSel)
	};
})()`

func probePageSignals(ctx context.Context, sess *Session, tab *tabEntry) pageSignalProbe {
	if val, err := sess.Eval(ctx, tab.sessionID, pageSignalProbeJS); err == nil && len(val) > 0 {
		var probe pageSignalProbe
		if json.Unmarshal(val, &probe) == nil {
			if probe.URL == "" {
				probe.URL = tab.url
			}
			if probe.Title == "" {
				probe.Title = tab.title
			}
			return probe
		}
	}
	u, title := sess.PageMeta(ctx, tab)
	return pageSignalProbe{URL: u, Title: title}
}

func parseHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func evaluateAuth(probe pageSignalProbe) AuthCheckResult {
	host := parseHost(probe.URL)
	signals := []string{}
	hasURL := authURLRe.MatchString(probe.URL)
	if hasURL {
		signals = append(signals, "auth-url-pattern")
	}
	combined := probe.Title + "\n" + probe.TextSample
	hasHigh, hasLow := authTextHighRe.MatchString(combined), authTextLowRe.MatchString(combined)
	if hasHigh {
		signals = append(signals, "auth-text-high-pattern")
	} else if hasLow {
		signals = append(signals, "auth-text-low-pattern")
	}
	if len(probe.AuthSelectors) > 0 {
		signals = append(signals, "selector:"+probe.AuthSelectors[0])
	}
	requires := hasURL || len(probe.AuthSelectors) > 0 || hasHigh
	reason := "No auth gate detected"
	if requires {
		reason = "Potential authentication or session gate detected"
	} else if hasLow {
		reason = "Login CTA text detected but no hard auth gate signal"
	}
	hint := ""
	if requires {
		lowerHost := strings.ToLower(host)
		switch {
		case strings.Contains(lowerHost, "google"):
			hint = "Google login requires human completion (including 2FA). Resume after signing in."
		case strings.Contains(lowerHost, "meta") || strings.Contains(lowerHost, "facebook") || strings.Contains(lowerHost, "instagram"):
			hint = "Meta/Facebook/Instagram login requires human completion. Resume after signing in."
		default:
			hint = "Potential login gate detected; please complete authentication manually before continuing."
		}
	}
	return AuthCheckResult{
		RequiresHumanLogin: requires, Reason: reason, Signals: signals,
		Host: host, URL: probe.URL, Title: probe.Title, HumanActionHint: hint,
	}
}

func classifyChallengeSignals(signals []string) string {
	for _, prefix := range []string{"cloudflare:", "google-risk:", "captcha:"} {
		for _, s := range signals {
			if strings.HasPrefix(s, prefix) {
				return strings.TrimSuffix(prefix, ":")
			}
		}
	}
	if len(signals) > 0 {
		return "unknown"
	}
	return "none"
}

func evaluateChallenge(probe pageSignalProbe) ChallengeCheckResult {
	host := parseHost(probe.URL)
	signals := []string{}
	if challengeCFURLRe.MatchString(probe.URL) {
		signals = append(signals, "cloudflare:url-pattern")
	}
	if challengeGoogURLRe.MatchString(probe.URL) {
		signals = append(signals, "google-risk:url-pattern")
	}
	combined := probe.Title + "\n" + probe.TextSample
	if challengeCFTextRe.MatchString(combined) {
		signals = append(signals, "cloudflare:text-pattern")
	}
	if challengeGoogTxtRe.MatchString(combined) {
		signals = append(signals, "google-risk:text-pattern")
	}
	if challengeCapTextRe.MatchString(combined) {
		signals = append(signals, "captcha:text-pattern")
	}
	for _, sel := range probe.ChallengeSelectors {
		if strings.Contains(sel, "cloudflare") || strings.Contains(sel, "cf-") {
			signals = append(signals, "cloudflare:selector:"+sel)
		} else {
			signals = append(signals, "captcha:selector:"+sel)
		}
	}
	challengeType := classifyChallengeSignals(signals)
	detected := challengeType != "none"
	recommended := "continue"
	if challengeType == "google-risk" {
		recommended = "api-preferred"
	} else if detected {
		recommended = "manual-handoff"
	}
	reason, hint := "No anti-bot challenge detected", ""
	if detected {
		reason = "Potential anti-bot challenge detected"
		switch challengeType {
		case "cloudflare":
			hint = "Cloudflare challenge detected. Do not bypass; complete verification manually."
		case "google-risk":
			hint = "Google risk verification detected. Prefer official API or manual handoff."
		case "captcha":
			hint = "CAPTCHA challenge detected. Do not bypass; complete verification manually."
		default:
			hint = "Anti-automation challenge detected. Complete verification manually before continuing."
		}
	}
	return ChallengeCheckResult{
		ChallengeDetected: detected, ChallengeType: challengeType, Reason: reason,
		Signals: signals, Host: host, URL: probe.URL, Title: probe.Title,
		RequiresHumanVerification: detected, HumanActionHint: hint, RecommendedPath: recommended,
	}
}

func normalizeRLAuthState(auth AuthCheckResult, challenge ChallengeCheckResult) string {
	if auth.RequiresHumanLogin {
		return "login_required"
	}
	if challenge.RequiresHumanVerification {
		return "unknown"
	}
	return "authenticated"
}

func normalizeRLChallengeState(challenge ChallengeCheckResult) string {
	if challenge.RequiresHumanVerification {
		return "challenge"
	}
	return "none"
}

// AuthCheck runs auth + challenge inspection on the active tab.
func AuthCheck(ctx context.Context, sess *Session, profile string) (map[string]any, error) {
	tab, err := sess.RequireActiveTab()
	if err != nil {
		return nil, err
	}
	probe := probePageSignals(ctx, sess, tab)
	auth, challenge := evaluateAuth(probe), evaluateChallenge(probe)
	return map[string]any{
		"success": true, "profile": profile, "auth": auth, "challenge": challenge,
		"rlAuthState":         normalizeRLAuthState(auth, challenge),
		"requiresHumanAction": auth.RequiresHumanLogin || challenge.RequiresHumanVerification,
	}, nil
}

// ChallengeCheck runs anti-bot/CAPTCHA inspection on the active tab (never bypasses).
func ChallengeCheck(ctx context.Context, sess *Session, profile string) (map[string]any, error) {
	tab, err := sess.RequireActiveTab()
	if err != nil {
		return nil, err
	}
	probe := probePageSignals(ctx, sess, tab)
	challenge := evaluateChallenge(probe)
	return map[string]any{
		"success": true, "profile": profile, "challenge": challenge,
		"rlChallengeState":    normalizeRLChallengeState(challenge),
		"requiresHumanAction": challenge.RequiresHumanVerification,
	}, nil
}

// Health reports profile, CDP, and active session status without launching a browser.
func Health(mgr *Manager) map[string]any {
	store := mgr.Store()
	names := store.Names()
	rows := make([]map[string]any, 0, len(names))
	browserReady, hasInactiveCDP := false, false
	for _, name := range names {
		prof, _ := store.Get(name)
		endpoint := ResolveCDPEndpoint(prof)
		sess := mgr.GetSession(name)
		running := sess != nil && sess.IsConnected()
		browserReady = browserReady || running
		hasInactiveCDP = hasInactiveCDP || (endpoint != "" && !running)
		var userDataDir, cdpEndpoint, launchMode any
		if prof.UserDataDir != "" {
			userDataDir = prof.UserDataDir
		}
		if endpoint != "" {
			cdpEndpoint = endpoint
		}
		connectedOverCDP := false
		if sess != nil {
			sess.mu.Lock()
			connectedOverCDP = sess.connectedOverCDP
			if sess.launchMode != "" {
				launchMode = sess.launchMode
			}
			sess.mu.Unlock()
		}
		rows = append(rows, map[string]any{
			"name": name, "userDataDir": userDataDir, "cdpEndpoint": cdpEndpoint,
			"cdpConfigured": endpoint != "", "running": running,
			"connectedOverCdp": connectedOverCDP, "launchMode": launchMode,
		})
	}
	recs := []string{}
	if len(rows) == 0 {
		recs = append(recs, "No configured profiles; browser_launch will use the default local profile.")
	}
	if hasInactiveCDP {
		recs = append(recs, "A CDP profile is configured but not running; launch or connect the browser before using it.")
	}
	return map[string]any{
		"ok": true, "browserReady": browserReady,
		"server": map[string]string{"name": ServerName, "version": ServerVersion},
		"runtime": map[string]string{
			"goVersion": runtime.Version(), "platform": runtime.GOOS,
			"workspaceRoot": store.WorkspaceRoot(), "profileRoot": store.ProfileRoot(),
		},
		"profiles": rows, "recommendations": recs,
	}
}
