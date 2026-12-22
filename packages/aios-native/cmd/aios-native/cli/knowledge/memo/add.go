package memo

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func resolveAgent(f flags) string {
	if v := trim(f.agent); v != "" {
		return v
	}
	return trim(os.Getenv("AIOS_AGENT_ID"))
}
func turn(id string) map[string]any {
	return map[string]any{"turnId": id, "turnType": "side", "environment": "memo", "hindsightStatus": "na", "outcome": "success"}
}
func turnID(space string) (string, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 36)
	suffix := strconv.FormatUint(binary.LittleEndian.Uint64(random[:])%2176782336, 36)
	return "memo:" + store.SanitizeSpace(space) + ":" + stamp + "-" + suffix, nil
}
func tags(text string) []string {
	refs := []string{}
	var tag strings.Builder
	active := false
	flush := func() {
		if tag.Len() > 0 {
			v := tag.String()
			if !contains(refs, v) {
				refs = append(refs, v)
			}
		}
		tag.Reset()
	}
	for _, r := range text {
		if active && (unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-') {
			tag.WriteRune(r)
			continue
		}
		flush()
		active = r == '#'
	}
	flush()
	return refs
}

var datePrefix = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})`)

func extractionDate(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	quoted, _ := json.Marshal(store.SliceUTF16(raw, 0, 60))
	m := datePrefix.FindStringSubmatch(raw)
	if m == nil {
		return "", &Error{"extraction:relative-date", "extraction date must be an absolute ISO date (got " + string(quoted) + "); resolve relative time to a calendar date first"}
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if year < 100 || d.Year() != year || int(d.Month()) != month || d.Day() != day {
		return "", &Error{"extraction:bad-date", "extraction date is not a calendar date: " + string(quoted)}
	}
	return m[0], nil
}

func composeAddText(positionals []string, f flags) string {
	posText := ""
	if len(positionals) > 1 {
		posText = trim(strings.Join(positionals[1:], " "))
	}
	bodyText := f.body
	switch {
	case bodyText != "" && posText != "":
		bodyText = bodyText + "\n" + posText
	case bodyText == "":
		bodyText = posText
	}
	if f.title == "" {
		return bodyText
	}
	if bodyText == "" {
		return f.title
	}
	return f.title + "\n" + bodyText
}

func composeAddRefs(text string, f flags) []string {
	refs := tags(text)
	for _, t := range f.tags {
		if t != "" && !contains(refs, t) {
			refs = append(refs, t)
		}
	}
	if f.kind != "" {
		ref := "kind:" + f.kind
		if !contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	if f.source != "" {
		ref := "source:" + f.source
		if !contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	return refs
}

func (c *command) add(argv []string) error {
	positionals, f, err := c.splitFlags(argv)
	if err != nil {
		return err
	}
	text := composeAddText(positionals, f)
	if text == "" {
		return usage("memo add requires text")
	}
	sanitized, err := safety.SanitizeIngress(text, safety.Options{Target: "memo entry"})
	if err != nil {
		return err
	}
	text = sanitized.Text
	if err := capacity(text, c.entryMax, "memo entry"); err != nil {
		return err
	}
	date, err := extractionDate(f.date)
	if err != nil {
		return err
	}
	id, err := turnID(c.space)
	if err != nil {
		return err
	}
	validAt := f.validAt
	if validAt == "" {
		validAt = date
	}
	scope := f.scope
	if scope == "" {
		scope = "project_shared"
	}
	storage, err := c.storage()
	if err != nil {
		return err
	}
	turnMeta := turn(id)
	if f.kind != "" {
		turnMeta["memoKind"] = f.kind
	}
	if f.title != "" {
		turnMeta["title"] = f.title
	}
	if f.source != "" {
		turnMeta["source"] = f.source
	}
	refs := composeAddRefs(text, f)
	record, err := c.s.Append(c.ctx, map[string]any{
		"storage":         storage,
		"space":           c.space,
		"text":            text,
		"refs":            refs,
		"scope":           scope,
		"agent":           resolveAgent(f),
		"runtimeIdentity": c.config.RuntimeIdentity,
		"validAt":         validAt,
		"entities":        strings.Split(f.entities, ","),
		"confidence":      f.confidence,
		"evidenceRef":     f.evidenceRef,
		"supersedes":      f.supersedes,
		"turn":            turnMeta,
		"trustChannel":    "cli",
	})
	if err != nil {
		return err
	}
	if record["claimStatus"] != "candidate" {
		if err := c.mirrorEvent(record, id); err != nil {
			return err
		}
	}
	eventID, _ := record["eventId"].(string)
	if f.json {
		payload := map[string]any{
			"eventId":     eventID,
			"storage":     storage,
			"space":       c.space,
			"scope":       record["scope"],
			"claimStatus": record["claimStatus"],
			"ts":          record["ts"],
			"text":        record["text"],
			"refs":        record["refs"],
		}
		if f.kind != "" {
			payload["kind"] = f.kind
		}
		if f.title != "" {
			payload["title"] = f.title
		}
		if f.source != "" {
			payload["source"] = f.source
		}
		if len(sanitized.Redactions) > 0 {
			payload["redactions"] = sanitized.Redactions
		}
		raw, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return err
		}
		c.log(string(raw))
		return nil
	}
	c.log("Memo added: " + eventID)
	if f.supersedeHint && len(f.supersedes) == 0 && trim(os.Getenv("AIOS_MEMO_SUPERSEDE_HINT")) != "0" {
		return c.hints(storage, text, resolveAgent(f), eventID)
	}
	return nil
}

func (c *command) hints(storage, text, agent, eventID string) error {
	rows, err := recall.ListMemoEvents(c.ctx, c.s, storage, recall.Options{Space: c.space, Limit: 500, Agent: agent})
	if err != nil {
		return err
	}
	type candidate struct {
		id, ts, text string
		score        float64
	}
	candidates := []candidate{}
	for _, row := range store.FilterTemporal(rows, "", false) {
		if row["eventId"] == eventID {
			continue
		}
		content, _ := row["text"].(string)
		if trim(content) == "" {
			continue
		}
		if score := recall.TextSimilarity(text, content); score >= 0.7 {
			candidates = append(candidates, candidate{row["eventId"].(string), row["ts"].(string), content, score})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].ts < candidates[j].ts
	})
	if len(candidates) > 3 {
		candidates = candidates[:3]
	}
	c.log(fmt.Sprintf("Hint: %d existing fact(s) look like earlier revisions of this entry:", len(candidates)))
	for _, candidate := range candidates {
		preview := candidate.text
		if store.LengthUTF16(preview) > 60 {
			preview = store.SliceUTF16(preview, 0, 59) + "…"
		}
		c.log(fmt.Sprintf("  %s (%.2f) %s", candidate.id, candidate.score, preview))
	}
	c.log("  No link was written. Pass --supersedes <ids> to retire them.")
	return nil
}
