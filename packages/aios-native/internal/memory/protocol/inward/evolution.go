package inward

import "context"

func (o *Owner) ReadPromotion(ctx context.Context, id any) (any, error) {
	return o.evolution.ReadPromotion(ctx, id)
}
func (o *Owner) ReadVerdict(ctx context.Context, id any) (any, error) {
	return o.evolution.ReadVerdict(ctx, id)
}
func (o *Owner) WritePromotion(ctx context.Context, value any) error {
	return o.evolution.WritePromotion(ctx, value)
}
func (o *Owner) WriteVerdict(ctx context.Context, value any) (any, error) {
	return o.evolution.WriteVerdict(ctx, value)
}
func (o *Owner) ListPromotions(ctx context.Context) ([]any, error) {
	return o.evolution.ListPromotions(ctx)
}
func (o *Owner) AppendPromotionAudit(ctx context.Context, value any) error {
	return o.evolution.AppendPromotionAudit(ctx, value)
}
