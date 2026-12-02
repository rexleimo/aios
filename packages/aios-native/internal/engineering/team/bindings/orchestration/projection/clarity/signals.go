package clarity

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"regexp"
	"strings"
)

type pattern struct{ id, label, expression string }

var sensitive = []pattern{{"sudo", "sudo command", `\bsudo\s+\S+`}, {"rm-rf", "rm -rf command", `\brm\s+-rf\b`}, {"chmod", "chmod command", `\bchmod\s+\S+`}, {"chown", "chown command", `\bchown\s+\S+`}, {"ssh", "ssh command", `\bssh\s+\S+`}, {"scp", "scp command", `\bscp\s+\S+`}, {"docker-push", "docker push", `\bdocker\s+push\b`}, {"npm-publish", "npm publish", `\bnpm\s+publish\b`}, {"git-push", "git push", `\bgit\s+push\b`}, {"kubectl-apply", "kubectl apply", `\bkubectl\s+apply\b`}, {"terraform-apply", "terraform apply", `\bterraform\s+apply\b`}, {"aws-cli", "aws cli", `\baws\s+\S+`}, {"gcloud-cli", "gcloud cli", `\bgcloud\s+\S+`}, {"az-cli", "az cli", `\baz\s+\S+`}}
var boundaries = []pattern{{"auth", "auth boundary", `\b(auth|authentication|authorize|authorization|login|oauth|token|credential|api[- ]?key|session cookie|secret)\b`}, {"payment", "payment boundary", `\b(payment|billing|invoice|charge|refund|payout|stripe|paypal|card)\b`}, {"policy", "policy boundary", `\b(policy|compliance|privacy|legal|regulation|gdpr|hipaa|soc2|pci)\b`}}

func str(v p.Value) string { return strings.TrimSpace(p.Coalesce(v, p.Str("")).String()) }
func obj(pairs ...any) p.Value {
	out := p.Obj()
	for n := 0; n < len(pairs); n += 2 {
		if value, ok := pairs[n+1].(p.Value); ok {
			out.Set(pairs[n].(string), value)
			continue
		}
		raw, err := p.MarshalJSONValue(pairs[n+1])
		if err != nil {
			panic(err)
		}
		value, err := p.Parse(raw)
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
func normalizeSnippet(value p.Value) string {
	return strings.Join(strings.Fields(str(value)), " ")
}
func snippets(run p.Value, boundary bool) []string {
	out := []string{}
	for _, job := range run.Get("jobRuns").Items {
		payload := job.Get("output").Get("payload")
		candidates := []p.Value{payload.Get("taskTitle")}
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
	runes := []rune(text)
	if len(runes) > 160 {
		return string(runes[:159]) + "..."
	}
	return text
}
func patternSignals(snippets []string, patterns []pattern) p.Value {
	out := p.Arr()
	seen := map[string]bool{}
	for _, snippet := range snippets {
		for _, descriptor := range patterns {
			compiled := regexp.MustCompile(descriptor.expression)
			subject := strings.ToLower(snippet)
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
func files(run p.Value) []string {
	out := []string{}
	for _, job := range run.Get("jobRuns").Items {
		for _, raw := range job.Get("output").Get("payload").Get("filesTouched").Items {
			out = append(out, str(raw))
		}
	}
	return uniq(out)
}
func refs(run p.Value, key string) []string {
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
