package artifacts

import (
	"context"
	"fmt"
	"regexp"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func fileSegment(id j.Value) (string, error) {
	id = j.Coalesce(id, j.Str(""))
	if err := id.CheckCoercion(); err != nil {
		return "", &text16.ValueError{Name: "TypeError", Message: err.Error()}
	}
	units := text16.Units(id.JSString())
	for index, unit := range units {
		if unit < 32 || unit < 128 && containsIllegal(unit) {
			units[index] = '-'
		}
	}
	return text16.FromUnits(units), nil
}

func containsIllegal(unit uint16) bool {
	for _, illegal := range `<>:"/\|?*` {
		if unit == uint16(illegal) {
			return true
		}
	}
	return false
}

var promotionIllegal = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func promotionSegment(id j.Value) (string, error) {
	if err := id.CheckCoercion(); err != nil {
		return "", &text16.ValueError{Name: "TypeError", Message: err.Error()}
	}
	return fileSegment(j.Str(promotionIllegal.ReplaceAllString(id.JSString(), "-")))
}

func (s *Evolution) PutVerdict(ctx context.Context, value j.Value) error {
	_, err := s.WriteVerdict(ctx, value)
	return err
}

func (s *Evolution) WriteVerdict(ctx context.Context, value j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	if s.prepare == nil {
		return j.Value{}, fmt.Errorf("Learning verdict validation/evaluation binding is required")
	}
	evaluated, err := s.prepare(value)
	if err != nil {
		return j.Value{}, err
	}
	segment, err := fileSegment(evaluated.Get("candidateId"))
	if err != nil {
		return j.Value{}, err
	}
	if err = writeJSON(ctx, s.root("verdicts", segment+".json"), evaluated); err != nil {
		return j.Value{}, err
	}
	return evaluated, nil
}

func (s *Evolution) ReadVerdict(ctx context.Context, id j.Value) (j.Value, error) {
	segment, err := fileSegment(id)
	if err != nil {
		return j.Value{}, err
	}
	return readJSON(ctx, s.root("verdicts", segment+".json"), j.Value{Kind: j.Null})
}
func (s *Evolution) ListVerdicts(ctx context.Context) (j.Value, error) {
	return s.list(ctx, "verdicts", "createdAt")
}
func (s *Evolution) ReadPromotion(ctx context.Context, id j.Value) (j.Value, error) {
	segment, err := promotionSegment(id)
	if err != nil {
		return j.Value{}, err
	}
	return readJSON(ctx, s.root("promotions", segment+".json"), j.Value{Kind: j.Null})
}
func (s *Evolution) WritePromotion(ctx context.Context, value j.Value) error {
	id, err := property(value, "candidateId")
	if err != nil {
		return err
	}
	segment, err := promotionSegment(id)
	if err != nil {
		return err
	}
	return writeJSON(ctx, s.root("promotions", segment+".json"), value)
}
func (s *Evolution) AppendPromotionAudit(ctx context.Context, value j.Value) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if value.Kind == j.Undefined {
		return files.AppendText(s.root("promotions", "promotion-audit.jsonl"), "undefined\n")
	}
	raw, err := j.Stringify(value, 0)
	if err != nil {
		return err
	}
	return files.AppendText(s.root("promotions", "promotion-audit.jsonl"), string(raw)+"\n")
}
func (s *Evolution) ListPromotions(ctx context.Context) (j.Value, error) {
	return s.list(ctx, "promotions", "updatedAt")
}
func (s *Evolution) ReadTriggerState(ctx context.Context) (j.Value, error) {
	missing := j.Obj(j.Field("lastRunAt", j.Value{Kind: j.Null}), j.Field("pendingCandidates", j.Num(0)), j.Field("lastTrigger", j.Value{Kind: j.Null}))
	return readJSON(ctx, s.root("trigger-state.json"), missing)
}
func (s *Evolution) WriteTriggerState(ctx context.Context, value j.Value) error {
	return writeJSON(ctx, s.root("trigger-state.json"), value)
}
