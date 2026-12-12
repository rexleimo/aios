// Package usage reads only counters and timing from upstream model responses.
package usage

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
)

// Metrics preserves the distinction between unreported values and actual zeroes.
type Metrics struct {
	Usage        *Tokens `json:"usage,omitempty"`
	FirstTokenMs *int64  `json:"firstTokenMs,omitempty"`
}

// Prompt includes cache reads and writes across all three protocols.
// Input retains the provider's own input count (uncached for Claude).
type Tokens struct {
	Input   *int64 `json:"input_tokens,omitempty"`
	Output  *int64 `json:"output_tokens,omitempty"`
	Prompt  *int64 `json:"prompt_tokens,omitempty"`
	Cached  *int64 `json:"cached_tokens,omitempty"`
	Written *int64 `json:"cache_write_tokens,omitempty"`
}

type Observer struct {
	*Metrics
	Started  time.Time
	Protocol registry.Protocol
}

type details struct {
	Cached *int64 `json:"cached_tokens"`
}
type counts struct {
	Input      *int64  `json:"input_tokens"`
	Output     *int64  `json:"output_tokens"`
	Prompt     *int64  `json:"prompt_tokens"`
	Completion *int64  `json:"completion_tokens"`
	Read       *int64  `json:"cache_read_input_tokens"`
	Written    *int64  `json:"cache_creation_input_tokens"`
	Chat       details `json:"prompt_tokens_details"`
	Responses  details `json:"input_tokens_details"`
}
type envelope struct {
	Usage *counts `json:"usage"`
}
type event struct {
	envelope
	Type         string                                     `json:"type"`
	Message      envelope                                   `json:"message"`
	Response     envelope                                   `json:"response"`
	Choices      []struct{ Delta struct{ Content string } } `json:"choices"`
	Delta        json.RawMessage                            `json:"delta"`
	ContentBlock struct{ Text string }                      `json:"content_block"`
}

func (e *event) hasText(protocol registry.Protocol) bool {
	switch protocol {
	case registry.Chat:
		return len(e.Choices) > 0 && e.Choices[0].Delta.Content != ""
	case registry.Responses:
		var text string
		return e.Type == "response.output_text.delta" && json.Unmarshal(e.Delta, &text) == nil && text != ""
	case registry.Claude:
		if e.Type == "content_block_start" {
			return e.ContentBlock.Text != ""
		}
		var delta struct{ Type, Text string }
		return e.Type == "content_block_delta" && json.Unmarshal(e.Delta, &delta) == nil && delta.Type == "text_delta" && delta.Text != ""
	}
	return false
}

// Observe ignores malformed or absent statistics. Never retain response text.
// After the first text delta, skip decoding ordinary token events entirely.
func (o *Observer) Observe(data []byte, stream bool) {
	if o == nil || ((!stream || o.FirstTokenMs != nil) && !bytes.Contains(data, []byte(`"usage"`))) {
		return
	}
	var e event
	if stream {
		if json.Unmarshal(data, &e) != nil {
			return
		}
		if o.FirstTokenMs == nil && e.hasText(o.Protocol) {
			ms := time.Since(o.Started).Milliseconds()
			o.FirstTokenMs = &ms
		}
		if o.Protocol == registry.Claude && e.Type == "message_start" {
			e.Usage = e.Message.Usage
		}
		if o.Protocol == registry.Responses {
			e.Usage = e.Response.Usage
		}
	} else if json.Unmarshal(data, &e.envelope) != nil {
		return
	}
	if e.Usage != nil {
		o.merge(e.Usage)
	}
}

func update(dst **int64, value *int64) {
	if value != nil && *value >= 0 && *value <= 1<<50 {
		*dst = value
	}
}

// Streaming counts are cumulative snapshots, not per-event increments.
func (o *Observer) merge(c *counts) {
	t := o.Usage
	if t == nil {
		t = &Tokens{}
	}
	switch o.Protocol {
	case registry.Chat:
		update(&t.Input, c.Prompt)
		update(&t.Output, c.Completion)
		update(&t.Cached, c.Chat.Cached)
		t.Prompt = t.Input
	case registry.Responses:
		update(&t.Input, c.Input)
		update(&t.Output, c.Output)
		update(&t.Cached, c.Responses.Cached)
		t.Prompt = t.Input
	case registry.Claude:
		update(&t.Input, c.Input)
		update(&t.Output, c.Output)
		update(&t.Cached, c.Read)
		update(&t.Written, c.Written)
		if t.Input != nil {
			sum := *t.Input
			if t.Cached != nil {
				sum += *t.Cached
			}
			if t.Written != nil {
				sum += *t.Written
			}
			t.Prompt = &sum
		}
	}
	if *t != (Tokens{}) {
		o.Usage = t
	}
}
