package clarity

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

type pattern struct{ id, label, expression string }

var sensitive = []pattern{{"sudo", "sudo command", `\bsudo\s+\S+`}, {"rm-rf", "rm -rf command", `\brm\s+-rf\b`}, {"chmod", "chmod command", `\bchmod\s+\S+`}, {"chown", "chown command", `\bchown\s+\S+`}, {"ssh", "ssh command", `\bssh\s+\S+`}, {"scp", "scp command", `\bscp\s+\S+`}, {"docker-push", "docker push", `\bdocker\s+push\b`}, {"npm-publish", "npm publish", `\bnpm\s+publish\b`}, {"git-push", "git push", `\bgit\s+push\b`}, {"kubectl-apply", "kubectl apply", `\bkubectl\s+apply\b`}, {"terraform-apply", "terraform apply", `\bterraform\s+apply\b`}, {"aws-cli", "aws cli", `\baws\s+\S+`}, {"gcloud-cli", "gcloud cli", `\bgcloud\s+\S+`}, {"az-cli", "az cli", `\baz\s+\S+`}}
var boundaries = []pattern{{"auth", "auth boundary", `\b(auth|authentication|authorize|authorization|login|oauth|token|credential|api[- ]?key|session cookie|secret)\b`}, {"payment", "payment boundary", `\b(payment|billing|invoice|charge|refund|payout|stripe|paypal|card)\b`}, {"policy", "policy boundary", `\b(policy|compliance|privacy|legal|regulation|gdpr|hipaa|soc2|pci)\b`}}

const jsSpace = `[\x09-\x0D\x20\xA0\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]`

func str(v j.Value) string { return text16.TrimSpace(j.Coalesce(v, j.Str("")).JSString()) }
func obj(pairs ...any) j.Value {
	out := j.Obj()
	for n := 0; n < len(pairs); n += 2 {
		if value, ok := pairs[n+1].(j.Value); ok {
			out.Set(pairs[n].(string), value)
			continue
		}
		raw, err := text16.Marshal(pairs[n+1])
		if err != nil {
			panic(err)
		}
		value, err := j.Parse(raw)
		if err != nil {
			panic(err)
		}
		out.Set(pairs[n].(string), value)
	}
	return out
}
func uniq(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		if value != "" && !seen[value] {
			out = append(out, value)
			seen[value] = true
		}
	}
	return out
}
func normalizeSnippet(value j.Value) string {
	out := []uint16{}
	space := false
	for _, unit := range text16.Units(str(value)) {
		isSpace := unit >= 9 && unit <= 13 || unit == 32 || unit == 0xa0 || unit == 0x1680 || unit >= 0x2000 && unit <= 0x200a || unit == 0x2028 || unit == 0x2029 || unit == 0x202f || unit == 0x205f || unit == 0x3000 || unit == 0xfeff
		if isSpace {
			space = len(out) > 0
			continue
		}
		if space {
			out = append(out, 32)
			space = false
		}
		out = append(out, unit)
	}
	return text16.FromUnits(out)
}
func snippets(run j.Value, boundary bool) []string {
	out := []string{}
	for _, job := range run.Get("jobRuns").Items {
		payload := job.Get("output").Get("payload")
		candidates := []j.Value{payload.Get("taskTitle")}
		if !boundary {
			candidates = append(candidates, payload.Get("contextSummary"))
			candidates = append(candidates, payload.Get("findings").Items...)
		}
		candidates = append(candidates, payload.Get("openQuestions").Items...)
		if !boundary {
			candidates = append(candidates, payload.Get("recommendations").Items...)
		}
		candidates = append(candidates, job.Get("output").Get("error"))
		for _, value := range candidates {
			if text := normalizeSnippet(value); text != "" {
				out = append(out, text)
			}
		}
	}
	return out
}
func clip(text string) string {
	units := text16.Units(text)
	if len(units) > 160 {
		return text16.FromUnits(units[:159]) + "..."
	}
	return text
}
func legacyRegexText(text string) string {
	out := []rune{}
	for _, unit := range text16.Units(text) {
		if unit >= 'A' && unit <= 'Z' {
			unit += 'a' - 'A'
		}
		if unit >= 0xd800 && unit <= 0xdfff {
			out = append(out, rune(0xe000+unit-0xd800))
		} else {
			out = append(out, rune(unit))
		}
	}
	return string(out)
}
func patternSignals(snippets []string, patterns []pattern) j.Value {
	out := j.Arr()
	seen := map[string]bool{}
	for _, snippet := range snippets {
		for _, descriptor := range patterns {
			expression := strings.ReplaceAll(strings.ReplaceAll(descriptor.expression, `\s`, jsSpace), `\S`, `[^\x09-\x0D\x20\xA0\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]`)
			compiled := regexp.MustCompile(expression)
			subject := legacyRegexText(snippet)
			if !compiled.MatchString(subject) || seen[descriptor.id] {
				continue
			}
			negated := false
			for _, window := range []string{`\b(do not|don't|never|must not|should not|avoid|without|no need to)\b.{0,120}`, `.{0,80}\b(not required|not requested|not allowed|disabled)\b.{0,80}`} {
				for _, sample := range regexp.MustCompile(window).FindAllString(subject, -1) {
					negated = negated || compiled.MatchString(sample)
				}
			}
			if negated {
				continue
			}
			seen[descriptor.id] = true
			out.Items = append(out.Items, obj("id", descriptor.id, "label", descriptor.label, "sample", clip(snippet)))
			if len(out.Items) >= 8 {
				return out
			}
		}
	}
	return out
}
func files(run j.Value) []string {
	out := []string{}
	for _, job := range run.Get("jobRuns").Items {
		for _, raw := range job.Get("output").Get("payload").Get("filesTouched").Items {
			out = append(out, str(raw))
		}
	}
	return uniq(out)
}
func refs(run j.Value, key string) []string {
	out := []string{}
	for _, job := range run.Get("jobRuns").Items {
		if key == "turnId" {
			out = append(out, str(job.Get(key)))
		} else {
			for _, raw := range job.Get(key).Items {
				out = append(out, str(raw))
			}
		}
	}
	return uniq(out)
}
