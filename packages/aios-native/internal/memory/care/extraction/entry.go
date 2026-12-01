package extraction

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const MaxEntities = 24

var Confidences = []string{"high", "medium"}

type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }
func Entities(value any) []string {
	out := []string{}
	seen := map[string]bool{}
	var list []any
	switch values := value.(type) {
	case []any:
		list = values
	case []string:
		for _, value := range values {
			list = append(list, value)
		}
	default:
		if !text16.Nullish(value) && value != "" {
			list = []any{value}
		}
	}
	for _, item := range list {
		value := text16.Text(item)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
			if len(out) == MaxEntities {
				break
			}
		}
	}
	return out
}
func quoted(value string, maximum int) string {
	data, _ := text16.Quote(text16.Slice(value, 0, maximum))
	return string(data)
}

var datePrefix = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})`)

func Date(value any, required bool) (string, error) {
	raw := text16.Text(value)
	if raw == "" {
		if required {
			return "", &Error{"extraction:missing-date", "extraction date is required: anchor the fact to an absolute ISO date"}
		}
		return "", nil
	}
	match := datePrefix.FindStringSubmatch(raw)
	if match == nil {
		return "", &Error{"extraction:relative-date", fmt.Sprintf("extraction date must be an absolute ISO date (got %s); resolve relative time to a calendar date first", quoted(raw, 60))}
	}
	year, _ := strconv.Atoi(match[1])
	month, _ := strconv.Atoi(match[2])
	day, _ := strconv.Atoi(match[3])
	probe := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if year < 100 || probe.Year() != year || int(probe.Month()) != month || probe.Day() != day {
		return "", &Error{"extraction:bad-date", "extraction date is not a calendar date: " + quoted(raw, 60)}
	}
	return match[1] + "-" + match[2] + "-" + match[3], nil
}
func Confidence(value any, required bool) (string, error) {
	raw := text16.RootLower(text16.Text(value))
	if raw == "" {
		if required {
			return "", &Error{"extraction:missing-confidence", "extraction confidence is required: high or medium"}
		}
		return "medium", nil
	}
	if raw != "high" && raw != "medium" {
		return "", &Error{"extraction:bad-confidence", "extraction confidence must be one of: high, medium (got " + quoted(raw, 40) + ")"}
	}
	return raw, nil
}
func EvidenceRef(value any, required bool) (string, error) {
	switch value.(type) {
	case []any, []string:
		return "", &Error{"extraction:single-evidence-only", "extraction evidence_ref must reference one and only one evidence; split multi-evidence entries instead of bundling them"}
	}
	raw := text16.Text(value)
	if raw == "" && required {
		return "", &Error{"extraction:missing-evidence", "extraction evidence_ref is required: attach the verification command, file:line, or doc path first"}
	}
	return raw, nil
}
func Fact(value any, required bool) (string, error) {
	raw := text16.Text(value)
	if raw == "" && required {
		return "", &Error{"extraction:missing-fact", "extraction fact is required: one self-contained durable statement"}
	}
	return raw, nil
}

type Input struct {
	Fact, Text, Entities, Date, ValidAt, EvidenceRef, EvidenceRefAlias, Confidence any
	RequireEvidence                                                                bool
}
type Entry struct {
	Text        string   `json:"text"`
	Entities    []string `json:"entities"`
	Date        string   `json:"date"`
	EvidenceRef string   `json:"evidenceRef"`
	Confidence  string   `json:"confidence"`
}

func first(a, b any) any {
	if text16.JSTruthy(a) {
		return a
	}
	return b
}
func Normalize(input Input) (Entry, error) {
	statement, err := Fact(first(input.Fact, input.Text), true)
	if err != nil {
		return Entry{}, err
	}
	entities := Entities(input.Entities)
	date, err := Date(first(input.Date, input.ValidAt), false)
	if err != nil {
		return Entry{}, err
	}
	evidence, err := EvidenceRef(first(input.EvidenceRef, input.EvidenceRefAlias), input.RequireEvidence)
	if err != nil {
		return Entry{}, err
	}
	confidence, err := Confidence(input.Confidence, false)
	if err != nil {
		return Entry{}, err
	}
	return Entry{statement, entities, date, evidence, confidence}, nil
}
