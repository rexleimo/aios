package planning

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Readiness struct {
	Verdict  string           `json:"verdict"`
	Blocked  []string         `json:"blockedReasons"`
	Warnings []string         `json:"warnings"`
	Next     []string         `json:"nextActions"`
	Evidence []map[string]any `json:"evidence"`
}

func ready() Readiness {
	return Readiness{Verdict: "ready", Blocked: []string{}, Warnings: []string{}, Next: []string{}, Evidence: []map[string]any{}}
}
func contained(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}
func PlanReadiness(root, rawPath string, now time.Time) (Readiness, error) {
	view := ready()
	invalid := func() (Readiness, error) {
		view.Verdict = "blocked"
		view.Blocked = []string{"invalid_plan_path"}
		view.Warnings = []string{"Plan artifact path must resolve inside the selected workspace."}
		view.Next = []string{"Use a workspace-contained plan artifact path."}
		return view, nil
	}
	pathValue := text16.TrimSpace(rawPath)
	display, absolute := "", ""
	if pathValue != "" {
		var err error
		root, err = filepath.Abs(root)
		if err != nil {
			return invalid()
		}
		absolute = pathValue
		if !filepath.IsAbs(absolute) {
			absolute = filepath.Join(root, absolute)
		}
		absolute, err = filepath.Abs(absolute)
		if err != nil || !contained(root, absolute) {
			return invalid()
		}
		display, err = filepath.Rel(root, absolute)
		if err != nil {
			return invalid()
		}
		display = filepath.ToSlash(display)
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			return invalid()
		}
		if realPath, err := filepath.EvalSymlinks(absolute); err == nil {
			if !contained(realRoot, realPath) {
				return invalid()
			}
		} else if !os.IsNotExist(err) {
			return invalid()
		}
	}
	if display == "" {
		view.Verdict = "blocked"
		view.Blocked = []string{"missing_plan_artifact"}
		view.Next = []string{"Create docs/plans/<date>-<topic>.md with Progress, Decision Log, Acceptance, and Next Actions sections."}
		return view, nil
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		if !os.IsNotExist(err) {
			return view, err
		}
		view.Verdict = "blocked"
		view.Blocked = []string{"missing_plan_artifact"}
		view.Next = []string{"Create or pass a readable plan artifact at " + display + " with Progress, Decision Log, Acceptance, and Next Actions sections."}
		return view, nil
	}
	markdown := text16.DecodeUTF8(raw)
	normalize := func(value string) string {
		return regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(text16.TrimSpace(value)), "")
	}
	headings := map[string]bool{}
	for _, line := range strings.Split(markdown, "\n") {
		line = text16.TrimSpace(line)
		count := 0
		for count < len(line) && line[count] == '#' {
			count++
		}
		if count < 1 || count > 6 || count == len(line) {
			continue
		}
		r, _ := utf8.DecodeRuneInString(line[count:])
		if r != '\ufeff' && (r == '\u0085' || !unicode.IsSpace(r)) {
			continue
		}
		if heading := text16.TrimSpace(line[count:]); heading != "" {
			headings[normalize(heading)] = true
		}
	}
	required := []string{"Progress", "Decision Log", "Acceptance", "Next Actions"}
	missing := []string{}
	for _, heading := range required {
		if !headings[normalize(heading)] {
			missing = append(missing, heading)
		}
	}
	stamp := now.UTC().Format("2006-01-02T15:04:05.000Z")
	if len(missing) > 0 {
		view.Verdict = "blocked"
		view.Blocked = []string{"missing_plan_headings"}
		for _, heading := range missing {
			view.Warnings = append(view.Warnings, "Missing plan heading: "+heading)
		}
		view.Next = []string{"Add required plan headings: Progress, Decision Log, Acceptance, Next Actions."}
		view.Evidence = []map[string]any{{"type": "file", "path": display, "summary": "Plan artifact was found but is missing required headings.", "createdAt": stamp}}
		return view, nil
	}
	summary := "Plan artifact includes required headings: Progress, Decision Log, Acceptance, Next Actions."
	space := `[\x09-\x0D\x20\xA0\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]*`
	if regexp.MustCompile(`>` + space + `AIOS Planning Contract \(schema v[23]\)`).MatchString(markdown) {
		summary = "Plan artifact includes a supported structured planning contract and required headings."
	}
	view.Evidence = []map[string]any{{"type": "file", "path": display, "summary": summary, "createdAt": stamp}}
	return view, nil
}

func OwnershipReadiness(dispatch dag.Dispatch, now time.Time) Readiness {
	view := ready()
	missing, wildcards := []dag.Job{}, []dag.Job{}
	for _, job := range dispatch.Jobs {
		if !job.Launch.Editable {
			continue
		}
		prefixes := []string{}
		seen := map[string]bool{}
		for _, prefix := range job.Launch.Prefixes {
			prefix = strings.ReplaceAll(text16.TrimSpace(prefix), "\\", "/")
			if !seen[prefix] {
				seen[prefix] = true
				prefixes = append(prefixes, prefix)
			}
		}
		if seen[""] {
			wildcards = append(wildcards, job)
			continue
		}
		if len(prefixes) == 0 {
			missing = append(missing, job)
			continue
		}
		id := text16.TrimSpace(job.ID)
		if id == "" {
			id = "unknown-job"
		}
		view.Evidence = append(view.Evidence, map[string]any{"type": "ownership", "path": strings.Join(prefixes, ","), "summary": "job " + id + " has owned path prefixes: " + strings.Join(prefixes, ", ") + ".", "createdAt": now.UTC().Format("2006-01-02T15:04:05.000Z")})
	}
	if len(missing) > 0 {
		view.Blocked = append(view.Blocked, "missing_owned_path_prefixes")
		for _, job := range missing {
			id := text16.TrimSpace(job.ID)
			if id == "" {
				id = "unknown-job"
			}
			view.Warnings = append(view.Warnings, "job "+id+" is write-capable but has no ownedPathPrefixes.")
		}
	}
	if len(wildcards) > 0 {
		view.Blocked = append(view.Blocked, "wildcard_owned_path_prefixes")
		for _, job := range wildcards {
			id := text16.TrimSpace(job.ID)
			if id == "" {
				id = "unknown-job"
			}
			view.Warnings = append(view.Warnings, "job "+id+" uses wildcard ownedPathPrefixes.")
		}
	}
	if len(view.Blocked) > 0 {
		view.Verdict = "blocked"
		view.Next = []string{"Add explicit ownedPathPrefixes for each write-capable phase/job/work item before live execution."}
	}
	return view
}
func MergeReadiness(values ...Readiness) Readiness {
	out := ready()
	rank := map[string]int{"ready": 0, "warning": 1, "blocked": 2}
	unique := func(dst, source []string) []string {
		seen := map[string]bool{}
		for _, s := range dst {
			seen[s] = true
		}
		for _, s := range source {
			if !seen[s] {
				dst = append(dst, s)
				seen[s] = true
			}
		}
		return dst
	}
	for _, value := range values {
		if rank[value.Verdict] > rank[out.Verdict] {
			out.Verdict = value.Verdict
		}
		out.Blocked = unique(out.Blocked, value.Blocked)
		out.Warnings = unique(out.Warnings, value.Warnings)
		out.Next = unique(out.Next, value.Next)
		out.Evidence = append(out.Evidence, value.Evidence...)
	}
	return out
}
