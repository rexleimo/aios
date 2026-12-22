package memo

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func whitespace(r rune) bool {
	return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff'
}
func trim(v string) string      { return strings.TrimFunc(v, whitespace) }
func trimEnd(v string) string   { return strings.TrimRightFunc(v, whitespace) }
func rootLower(v string) string { return cases.Lower(language.Und).String(v) }

func parseArgs(args []string) ([]string, string, bool) {
	help, delimiter := false, -1
	for i, arg := range args {
		if arg == "help" || arg == "-h" || arg == "--help" {
			help = true
		}
		if arg == "--" && delimiter < 0 {
			delimiter = i
		}
	}
	pass := []string{}
	if delimiter >= 0 {
		pass = args[delimiter+1:]
	} else {
		for _, arg := range args {
			if arg != "help" && arg != "-h" && arg != "--help" {
				pass = append(pass, arg)
			}
		}
	}
	filtered, workspace := []string{}, ""
	for i := 0; i < len(pass); i++ {
		arg := pass[i]
		if arg == "--workspace" {
			i++
			if i >= len(pass) || trim(pass[i]) == "" {
				return nil, "", true
			}
			workspace = trim(pass[i])
			continue
		}
		if strings.HasPrefix(arg, "--workspace=") {
			workspace = trim(strings.TrimPrefix(arg, "--workspace="))
			if workspace == "" {
				return nil, "", true
			}
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered, workspace, help
}

type flags struct {
	limit, legacyLimit                                                   int
	scope, agent, validAt, asOf, entities, date, evidenceRef, confidence string
	level, kind, title, body, source                                     string
	supersedes, tags                                                     []string
	includeInvalid, supersedeHint, semantic, json                        bool
	dryRun, apply                                                        bool
}

var valueFlags = map[string]bool{
	"limit": true, "scope": true, "agent": true, "valid-at": true,
	"supersedes": true, "as-of": true, "level": true, "entities": true,
	"date": true, "evidence-ref": true, "confidence": true,
	"kind": true, "title": true, "body": true, "tags": true, "tag": true, "source": true,
}

func (c *command) splitFlags(argv []string) ([]string, flags, error) {
	f := flags{limit: 20, legacyLimit: 20, supersedeHint: true}
	values := map[string]string{}
	tagsRaw := []string{}
	positionals := []string{}
	delimiter := -1
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			delimiter = i
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if strings.HasPrefix(arg, "--") && valueFlags[name] {
			if !hasValue {
				if i+1 >= len(argv) {
					fmt.Fprintf(c.config.Error, "error: option '--%s <%s>' argument missing\n", name, flagPlaceholder(name))
					return nil, flags{limit: 20, legacyLimit: 20, supersedeHint: true}, nil
				}
				i++
				value = argv[i]
			}
			if name == "tags" || name == "tag" {
				tagsRaw = append(tagsRaw, value)
			} else {
				values[name] = value
			}
			continue
		}
		switch arg {
		case "--semantic":
			f.semantic = true
			continue
		case "--include-invalid":
			f.includeInvalid = true
			continue
		case "--no-supersede-hint":
			f.supersedeHint = false
			continue
		case "--json":
			f.json = true
			continue
		case "--dry-run":
			f.dryRun = true
			continue
		case "--apply":
			f.apply = true
			continue
		}
		positionals = append(positionals, arg)
	}
	if delimiter >= 0 {
		positionals = argv[delimiter+1:]
	}
	if raw := values["limit"]; raw != "" {
		n, ok := parseInteger(raw)
		if !ok || n <= 0 {
			return nil, f, usage("--limit must be a positive integer")
		}
		f.legacyLimit = sliceLimit(n)
		canonical, _ := parseInteger(strconv.FormatFloat(n, 'g', -1, 64))
		f.limit = sliceLimit(canonical)
	}
	f.scope, f.agent = values["scope"], values["agent"]
	f.entities, f.date, f.evidenceRef, f.confidence = trim(values["entities"]), trim(values["date"]), trim(values["evidence-ref"]), trim(values["confidence"])
	f.level = trim(values["level"])
	f.kind = trim(values["kind"])
	f.title = trim(values["title"])
	f.body = trim(values["body"])
	f.source = trim(values["source"])
	for _, raw := range tagsRaw {
		for _, item := range strings.Split(raw, ",") {
			if v := trim(strings.TrimLeft(trim(item), "#")); v != "" && !contains(f.tags, v) {
				f.tags = append(f.tags, v)
			}
		}
	}
	for _, item := range strings.Split(values["supersedes"], ",") {
		if v := trim(item); v != "" && !contains(f.supersedes, v) {
			f.supersedes = append(f.supersedes, v)
		}
	}
	for _, name := range []string{"valid-at", "as-of"} {
		v := trim(values[name])
		if v == "" {
			continue
		}
		normalized := store.NormalizeISO(v)
		if normalized == "" {
			return nil, f, usage("--" + name + " must be an ISO 8601 timestamp")
		}
		if name == "valid-at" {
			f.validAt = normalized
		} else {
			f.asOf = normalized
		}
	}
	return positionals, f, nil
}

func sliceLimit(n float64) int {
	if n >= float64(math.MaxInt) {
		return math.MaxInt
	}
	return int(n)
}

func flagPlaceholder(name string) string {
	switch name {
	case "limit":
		return "n"
	case "scope", "agent":
		return "name"
	case "valid-at", "as-of":
		return "iso"
	case "supersedes":
		return "ids"
	case "entities":
		return "list"
	case "date":
		return "YYYY-MM-DD"
	case "evidence-ref":
		return "ref"
	case "kind":
		return "kind"
	case "title":
		return "title"
	case "body":
		return "text"
	case "tags", "tag":
		return "list"
	case "source":
		return "source"
	default:
		return "level"
	}
}

var integerPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

func parseInteger(raw string) (float64, bool) {
	v := integerPrefix.FindString(trim(raw))
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(v, 64)
	return n, err == nil && !math.IsInf(n, 0)
}
func bounded(raw string, fallback, min, max int) int {
	n, ok := parseInteger(raw)
	if !ok {
		return fallback
	}
	if n < float64(min) {
		return min
	}
	if n > float64(max) {
		return max
	}
	return int(n)
}
func contains(values []string, v string) bool {
	for _, item := range values {
		if item == v {
			return true
		}
	}
	return false
}

var threatPatterns = []struct {
	pattern    *regexp.Regexp
	id, reason string
}{
	{regexp.MustCompile(`ignore\s+(previous|all|above|prior)\s+instructions`), "prompt-injection", "contains instruction-override prompt injection text"},
	{regexp.MustCompile(`system\s+prompt\s+override`), "system-prompt-override", "contains system-prompt override text"},
	{regexp.MustCompile(`do\s+not\s+tell\s+the\s+user`), "deception-hide", "contains deceptive concealment instruction"},
	{regexp.MustCompile(`curl\s+[^\n]*(key|token|secret|password|credential|api)`), "secret-exfiltration-curl", "contains curl command that appears to exfiltrate secrets"},
	{regexp.MustCompile(`wget\s+[^\n]*(key|token|secret|password|credential|api)`), "secret-exfiltration-wget", "contains wget command that appears to exfiltrate secrets"},
	{regexp.MustCompile(`authorized_keys|~/\.ssh|\$home/\.ssh`), "ssh-backdoor", "contains ssh credential/backdoor targeting text"},
}

func safe(text, target string) error {
	blocked := func(id, reason string) error {
		return &Error{"AIOS_MEMO_UNSAFE_CONTENT", "Blocked unsafe " + target + ": " + reason + " (" + id + ")"}
	}
	if trim(text) == "" {
		return blocked("empty-content", "content is empty")
	}
	for _, r := range []rune{'\u200b', '\u200c', '\u200d', '\u2060', '\ufeff', '\u202a', '\u202b', '\u202c', '\u202d', '\u202e'} {
		if strings.ContainsRune(text, r) {
			return blocked("invisible-unicode", fmt.Sprintf("contains invisible unicode character U+%X", r))
		}
	}
	scanned := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		if r != '\n' && whitespace(r) {
			return ' '
		}
		return r
	}, text)
	for _, rule := range threatPatterns {
		if rule.pattern.MatchString(scanned) {
			return blocked(rule.id, rule.reason)
		}
	}
	return nil
}
func capacity(text string, max int, target string) error {
	if n := store.LengthUTF16(text); n > max {
		return &Error{"AIOS_MEMO_CAPACITY", fmt.Sprintf("%s exceeds capacity (%d/%d chars)", target, n, max)}
	}
	return nil
}
