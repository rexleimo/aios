package automatic

import (
	"context"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type PromotionInput struct{ SessionID, Agent, Storage, Space, PromotionOf string }
type Promoted struct {
	EventID     string `json:"eventId"`
	Superseded  string `json:"superseded"`
	ClaimStatus string `json:"claimStatus"`
}
type Promotion struct {
	Status   string     `json:"status"`
	Reason   string     `json:"reason,omitempty"`
	Promoted []Promoted `json:"promoted"`
}

// PromoteLegacySession preserves only the directly exported legacy identity seam.
// No denied candidate decision, CLI route or automatic trigger calls this method.
func (s *Service) PromoteLegacySession(ctx context.Context, input PromotionInput) (Promotion, error) {
	result := Promotion{Promoted: []Promoted{}}
	if s == nil || s.Canonical == nil || input.SessionID == "" {
		result.Status, result.Reason = "skipped", "missing-root-or-session"
		return result, nil
	}
	storage := text(input.Storage)
	var err error
	if storage == "" {
		storage, err = s.Auxiliary.ActiveStorage()
		if err != nil {
			return Promotion{}, err
		}
	}
	space := input.Space
	if space == "" {
		space = "default"
	}
	prefix := "auto-session:" + text(input.SessionID)
	rows, err := s.Canonical.Collect(ctx, storage, space)
	if err != nil {
		result.Status, result.Reason = "skipped", "events-unreadable"
		return result, nil
	}
	superseded := map[string]bool{}
	for _, row := range rows {
		for _, id := range store.Supersedes(row["supersedes"]) {
			superseded[id] = true
		}
	}
	for _, target := range rows {
		if target["kind"] != "memo" || target["scope"] != "agent_private" || superseded[text(target["eventId"])] {
			continue
		}
		source := text(store.Fields(target["provenance"])["sourceRef"])
		match := source == prefix
		for _, ref := range store.Refs(target["refs"]) {
			if ref == prefix {
				match = true
			}
		}
		if !match {
			continue
		}
		agent := text(input.Agent)
		if agent == "" {
			agent = text(target["agent"])
		}
		event, err := s.Auxiliary.Append(ctx, map[string]any{"storage": storage, "space": space, "text": target["text"], "refs": target["refs"], "scope": "project_shared", "agent": agent, "validAt": target["validAt"], "supersedes": []string{text(target["eventId"])}, "promotionOf": text(input.PromotionOf), "runtimeIdentity": autoIdentity(agent, text(input.SessionID), "", prefix+":promoted", text16.JSString(target["text"]), true)})
		if err != nil {
			continue
		}
		result.Promoted = append(result.Promoted, Promoted{text(event["eventId"]), text(target["eventId"]), text(event["claimStatus"])})
	}
	result.Status = "nothing-to-promote"
	if len(result.Promoted) > 0 {
		result.Status = "promoted"
	}
	return result, nil
}
