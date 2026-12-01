package turn

import (
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const DeclarationInstruction = "\n## AIOS MEMORY DECLARATION\nWhen you finish, append a single trailing line declaring what this turn\nproduced, so project memory can be updated accurately. The model that wrote\nthis reply is the only one who knows the truth — do not let a fallback guess.\nFormat (exactly one block, at the very end of your reply):\n  <!--memory: verified=yes|no, useful=<eventId1,eventId2>, conclusion=<one-line takeaway> -->\n- verified=yes only when this turn produced a confirmed, durable fact\n  (e.g. a fix you ran and verified, a root cause you established).\n- useful: list the recalled eventIds above that you actually referenced. Omit if none.\n- conclusion: one line capturing the takeaway; omit if nothing durable.\n"

func AttachRecall(prompt, recall, route string) string {
	recall = text16.TrimSpace(recall)
	if recall == "" || route != "single" {
		return prompt
	}
	return recall + "\n" + DeclarationInstruction + "\n" + prompt
}

type Declaration struct {
	Found      bool
	Verified   *bool
	Useful     []string
	Conclusion string
}

func ParseDeclaration(output string) Declaration {
	result := Declaration{Useful: []string{}}
	start := strings.LastIndex(output, "<!--memory:")
	if start < 0 {
		return result
	}
	body := output[start+len("<!--memory:"):]
	end := strings.Index(body, "-->")
	if end < 0 {
		return result
	}
	body = text16.TrimSpace(body[:end])
	if body == "" {
		return result
	}
	result.Found = true
	if m := regexp.MustCompile(`(?i)verified\s*[:=]\s*([^\s,;|}]+)`).FindStringSubmatch(body); m != nil {
		value := strings.ToLower(text16.TrimSpace(m[1]))
		yes, no := true, false
		if Member(value, []string{"yes", "true", "y", "1", "ok", "verified"}) {
			result.Verified = &yes
		}
		if Member(value, []string{"no", "false", "n", "0", "unverified", "not"}) {
			result.Verified = &no
		}
	}
	if m := regexp.MustCompile(`(?i)useful\s*[:=]\s*([^\s|}]+(?:\s*,\s*[^\s|}]+)*)`).FindStringSubmatch(body); m != nil {
		for _, id := range strings.Split(m[1], ",") {
			if id = text16.TrimSpace(id); id != "" {
				result.Useful = append(result.Useful, id)
			}
		}
	}
	if m := regexp.MustCompile(`(?i)conclusion\s*[:=]\s*([^|}]*)`).FindStringSubmatch(body); m != nil {
		result.Conclusion = text16.TrimSpace(m[1])
	}
	return result
}
func StripDeclaration(output string) string {
	index := strings.LastIndex(output, "<!--memory:")
	if index < 0 || !strings.Contains(output[index:], "-->") {
		return output
	}
	return strings.TrimRight(output[:index], " \r\n\t")
}
