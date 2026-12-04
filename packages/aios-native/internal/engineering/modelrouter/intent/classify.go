// Package intent handles model-reported intent and tool continuations.
package intent

import (
	"context"
	"encoding/json"
	"strings"
)

type Config struct {
	Enabled             *bool           `json:"enabled,omitempty"`
	ClassifierModel     string          `json:"classifierModel"`
	ConfidenceThreshold json.RawMessage `json:"confidenceThreshold,omitempty"`
	Intents             []Label         `json:"intents"`
}

type Label struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	ModelID     string `json:"modelId"`
}

type Result struct {
	Label
	ClassifierModel string
	Confidence      *float64
}

type Ask func(ctx context.Context, model, prompt string) (string, error)

type Engine struct {
	model     string
	labels    map[string]Label
	prompt    string
	threshold *float64
	turns     turnCache
}

func New(config *Config) *Engine {
	if config == nil || (config.Enabled != nil && !*config.Enabled) || strings.TrimSpace(config.ClassifierModel) == "" {
		return nil
	}
	e := &Engine{model: strings.TrimSpace(config.ClassifierModel), labels: make(map[string]Label)}
	e.threshold, _ = confidence(config.ConfidenceThreshold)
	var labels strings.Builder
	for _, label := range config.Intents {
		label.ID = normalizeLabel(label.ID)
		label.ModelID = strings.TrimSpace(label.ModelID)
		if label.ID == "" || label.ModelID == "" || e.labels[label.ID].ID != "" {
			continue
		}
		e.labels[label.ID] = label
		labels.WriteString("- " + label.ID + ": " + strings.TrimSpace(label.Description) + "\n")
	}
	if len(e.labels) == 0 {
		return nil
	}
	format := `{"intent":"<id>"}`
	if e.threshold != nil {
		format = `{"intent":"<id>","confidence":<0..1>}`
	}
	e.prompt = "You are a routing classifier. Read the user message and pick exactly one intent id from the list below.\n" +
		"Reply with ONLY a JSON object: " + format + ". No prose, no markdown, no explanation.\n\nIntents:\n" +
		labels.String() + "\nUser message:\n"
	return e
}

// Select asks for a label only on a fresh user turn. Cache entries contain the
// configured route and classifier outcome. Prompts and session IDs stay out.
func (e *Engine) Select(ctx context.Context, request Request, ask Ask) *Result {
	if e == nil {
		return nil
	}
	text, key := request.turn()
	if text == "" || request.opaque() {
		return e.turns.get(key)
	}
	sequence := e.turns.begin(key)
	raw, err := ask(ctx, e.model, e.prompt+prefixUTF16(text, 4000))
	if err != nil || ctx.Err() != nil {
		return nil
	}
	result := e.parse(raw)
	if result != nil {
		e.turns.remember(key, sequence, result)
	}
	return result
}

func (e *Engine) parse(text string) *Result {
	var output struct {
		Intent     string          `json:"intent"`
		Confidence json.RawMessage `json:"confidence"`
	}
	if json.Unmarshal([]byte(text), &output) != nil {
		start, end := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
		if start < 0 || end <= start || json.Unmarshal([]byte(text[start:end+1]), &output) != nil {
			return nil
		}
	}
	label, ok := e.labels[normalizeLabel(output.Intent)]
	conf, valid := confidence(output.Confidence)
	if !ok || !valid || (e.threshold != nil && (conf == nil || *conf < *e.threshold)) {
		return nil
	}
	return &Result{Label: label, ClassifierModel: e.model, Confidence: conf}
}

func confidence(raw json.RawMessage) (*float64, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	var value *float64
	if json.Unmarshal(raw, &value) != nil || value == nil || *value < 0 || *value > 1 {
		return nil, false
	}
	return value, true
}

func normalizeLabel(text string) string { return strings.ToLower(strings.TrimSpace(text)) }

func prefixUTF16(text string, limit int) string {
	for index, ch := range text {
		limit--
		if ch > 0xffff {
			limit--
		}
		if limit < 0 {
			return text[:index]
		}
	}
	return text
}
