package groupchat

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
)

// SpawnInput is the source callback contract after canonical prompt preparation.
type SpawnInput struct {
	Role         string        `json:"role"`
	Speaker      string        `json:"speaker"`
	Item         *dag.WorkItem `json:"workItem"`
	History      []Entry       `json:"conversationHistory"`
	System       string        `json:"systemPrompt"`
	Conversation string        `json:"conversationPrompt"`
	User         string        `json:"userPrompt"`
}
type SpawnPort interface {
	Spawn(context.Context, SpawnInput) (Response, error)
}
type ManagedSpeaker struct {
	Spawn       SpawnPort
	Compression turn.CompressionPort
	Systems     map[string]SystemInput
	Items       []dag.WorkItem
	Delivered   string
	Redact      func(string) string
}

func (s ManagedSpeaker) Speak(ctx context.Context, r Request) (Response, error) {
	items := s.Items
	if r.Item != nil {
		items = []dag.WorkItem{*r.Item}
	}
	system, prompt := speakerPrompt(r, s.Systems[r.Role], items, s.Delivered)
	observed := prompt
	if s.Redact != nil {
		observed = s.Redact(prompt)
	}
	if _, err := compressTurn(ctx, s.Compression, r, "pre_send", observed); err != nil {
		return Response{}, err
	}
	result, err := s.Spawn.Spawn(ctx, SpawnInput{r.Role, r.Speaker, r.Item, r.History.Entries(), system, prompt, prompt})
	if err != nil {
		return Response{}, err
	}
	if result.Raw != "" {
		packet, err := compressTurn(ctx, s.Compression, r, "post_receive", result.Raw)
		if err != nil {
			return Response{}, err
		}
		if packet.HasRefs {
			result.Raw = string(packet.JSON)
		}
	}
	return result, nil
}
