package artifacts

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

func fileSegment(id any) string {
	raw := stringField(id)
	return strings.Map(func(r rune) rune {
		if r < 32 || (r < 128 && strings.ContainsRune(`<>:"/\|?*`, r)) {
			return '-'
		}
		return r
	}, raw)
}

var promotionIllegal = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func promotionSegment(id any) string {
	return fileSegment(promotionIllegal.ReplaceAllString(stringField(id), "-"))
}

func (s *Evolution) PutVerdict(ctx context.Context, value any) error {
	_, err := s.WriteVerdict(ctx, value)
	return err
}

func (s *Evolution) WriteVerdict(ctx context.Context, value any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.prepare == nil {
		return nil, fmt.Errorf("Learning verdict validation/evaluation binding is required")
	}
	evaluated, err := s.prepare(value)
	if err != nil {
		return nil, err
	}
	id, _ := property(evaluated, "candidateId")
	segment := fileSegment(id)
	if err = writeJSON(ctx, s.root("verdicts", segment+".json"), evaluated); err != nil {
		return nil, err
	}
	return evaluated, nil
}

func (s *Evolution) ReadVerdict(ctx context.Context, id any) (any, error) {
	return readJSON(ctx, s.root("verdicts", fileSegment(id)+".json"), nil)
}

func (s *Evolution) ListVerdicts(ctx context.Context) ([]any, error) {
	return s.list(ctx, "verdicts", "createdAt")
}

func (s *Evolution) ReadPromotion(ctx context.Context, id any) (any, error) {
	return readJSON(ctx, s.root("promotions", promotionSegment(id)+".json"), nil)
}

func (s *Evolution) WritePromotion(ctx context.Context, value any) error {
	id, err := property(value, "candidateId")
	if err != nil {
		return err
	}
	return writeJSON(ctx, s.root("promotions", promotionSegment(id)+".json"), value)
}

func (s *Evolution) AppendPromotionAudit(ctx context.Context, value any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return files.AppendText(s.root("promotions", "promotion-audit.jsonl"), string(raw)+"\n")
}

func (s *Evolution) ListPromotions(ctx context.Context) ([]any, error) {
	return s.list(ctx, "promotions", "updatedAt")
}

func (s *Evolution) ReadTriggerState(ctx context.Context) (any, error) {
	missing := map[string]any{
		"lastRunAt":         nil,
		"pendingCandidates": float64(0),
		"lastTrigger":       nil,
	}
	return readJSON(ctx, s.root("trigger-state.json"), missing)
}

func (s *Evolution) WriteTriggerState(ctx context.Context, value any) error {
	return writeJSON(ctx, s.root("trigger-state.json"), value)
}
