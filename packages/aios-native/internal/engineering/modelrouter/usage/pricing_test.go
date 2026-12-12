package usage

import "testing"

func TestEstimate(t *testing.T) {
	input, output, read, write := 2.0, 10.0, 0.5, 4.0
	rates := &Rates{Input: &input, Output: &output, Cached: &read, CacheWrite: &write}
	prompt, generated, hits, created := int64(100), int64(9), int64(80), int64(3)
	tokens := &Tokens{Prompt: &prompt, Output: &generated, Cached: &hits, Written: &created}
	// 17*2 + 80*0.5 + 3*4 + 9*10 = 176 microdollars.
	e := rates.Estimate(tokens, Classification{}, "", nil)
	if e.CostUSD == nil || *e.CostUSD != 0.000176 || e.BaselineCostUSD != nil {
		t.Fatalf("unexpected estimate %+v", e)
	}
	if rates.Estimate(tokens, Classification{Called: true}, "default", rates).CostUSD != nil {
		t.Fatal("unknown classifier charge was counted as free")
	}
	free := 0.0
	zero := &Rates{Input: &free, Output: &free}
	if got := zero.Price(tokens); got == nil || *got != 0 {
		t.Fatal("explicit free tier lost")
	}
	if (&Rates{Input: &input}).Price(tokens) != nil || rates.Price(nil) != nil {
		t.Fatal("missing rate or usage fabricated")
	}
	hits = 100
	if rates.Price(tokens) != nil {
		t.Fatal("cache reads plus writes exceed prompt")
	}
}
