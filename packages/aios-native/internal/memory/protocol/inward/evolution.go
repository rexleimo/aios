package inward

import (
	"context"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (o *Owner) ReadPromotion(ctx context.Context, id j.Value) (j.Value, error) {
	return o.evolution.ReadPromotion(ctx, id)
}
func (o *Owner) ReadVerdict(ctx context.Context, id j.Value) (j.Value, error) {
	return o.evolution.ReadVerdict(ctx, id)
}
func (o *Owner) WritePromotion(ctx context.Context, value j.Value) error {
	return o.evolution.WritePromotion(ctx, value)
}
func (o *Owner) WriteVerdict(ctx context.Context, value j.Value) (j.Value, error) {
	return o.evolution.WriteVerdict(ctx, value)
}
func (o *Owner) ListPromotions(ctx context.Context) (j.Value, error) {
	return o.evolution.ListPromotions(ctx)
}
func (o *Owner) AppendPromotionAudit(ctx context.Context, value j.Value) error {
	return o.evolution.AppendPromotionAudit(ctx, value)
}
