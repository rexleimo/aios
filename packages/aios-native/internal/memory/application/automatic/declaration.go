package automatic

import (
	"regexp"
	"strings"
)

const DeclarationOpen = "<!--memory:"
const DeclarationClose = "-->"

const jsSpaceClass = `[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var spaceInside = jsSpaceClass[1 : len(jsSpaceClass)-1]
var verifiedField = regexp.MustCompile(`(?i)verified` + jsSpaceClass + `*[:=]` + jsSpaceClass + `*([^` + spaceInside + `,;|}]+)`)
var usefulField = regexp.MustCompile(`(?i)useful` + jsSpaceClass + `*[:=]` + jsSpaceClass + `*([^` + spaceInside + `|}]+(?:` + jsSpaceClass + `*,` + jsSpaceClass + `*[^` + spaceInside + `|}]+)*)`)
var conclusionField = regexp.MustCompile(`(?i)conclusion` + jsSpaceClass + `*[:=]` + jsSpaceClass + `*([^|}]*)`)

type Declaration struct {
	Found      bool
	Verified   *bool
	Useful     []string
	Conclusion *string
}

func ParseDeclaration(output any) Declaration {
	source := ""
	if jsTruthy(output) {
		source = jsString(output)
	}
	result := Declaration{Useful: []string{}}
	open := strings.LastIndex(source, DeclarationOpen)
	if open < 0 {
		return result
	}
	after := open + len(DeclarationOpen)
	close := strings.Index(source[after:], DeclarationClose)
	if close < 0 {
		return result
	}
	body := trimSpace(source[after : after+close])
	if body == "" {
		return result
	}
	result.Found = true
	if match := verifiedField.FindStringSubmatch(body); match != nil {
		value := strings.ToLower(trimSpace(match[1]))
		switch value {
		case "yes", "true", "y", "1", "ok", "verified":
			v := true
			result.Verified = &v
		case "no", "false", "n", "0", "unverified", "not":
			v := false
			result.Verified = &v
		}
	}
	if match := usefulField.FindStringSubmatch(body); match != nil {
		for _, id := range strings.Split(match[1], ",") {
			id = trimSpace(id)
			if id != "" {
				result.Useful = append(result.Useful, id)
			}
		}
	}
	if match := conclusionField.FindStringSubmatch(body); match != nil {
		if value := trimSpace(match[1]); value != "" {
			result.Conclusion = &value
		}
	}
	return result
}
func StripDeclaration(output any) string {
	source := ""
	if jsTruthy(output) {
		source = jsString(output)
	}
	open := strings.LastIndex(source, DeclarationOpen)
	if open < 0 {
		return source
	}
	if strings.Index(source[open+len(DeclarationOpen):], DeclarationClose) < 0 {
		return source
	}
	return strings.TrimRightFunc(source[:open], isSpace)
}
func InferVerification(explicit any) bool { value, ok := explicit.(bool); return ok && value }
func DeclarationInstruction() string {
	return "\n## AIOS MEMORY DECLARATION\nWhen you finish, append a single trailing line declaring what this turn\nproduced, so project memory can be updated accurately. The model that wrote\nthis reply is the only one who knows the truth — do not let a fallback guess.\nFormat (exactly one block, at the very end of your reply):\n  <!--memory: verified=yes|no, useful=<eventId1,eventId2>, conclusion=<one-line takeaway> -->\n- verified=yes only when this turn produced a confirmed, durable fact\n  (e.g. a fix you ran and verified, a root cause you established).\n- useful: list the recalled eventIds above that you actually referenced. Omit if none.\n- conclusion: one line capturing the takeaway; omit if nothing durable.\n"
}
