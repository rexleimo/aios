package scheduling

import (
	"reflect"
	"testing"
	"time"
)

func TestSourceStringCoercionPreservesDeclaredJsonValues(t *testing.T) {
	result, err := Normalize(map[string]any{"sessionId": float64(7), "outcome": "success", "stage": " VALIDATION ", "evidence": []any{float64(0), false, []any{"x", "y"}, nil}, "selfReport": map[string]any{"progressMade": true, "blockedReason": 12, "summary": false}}, time.UnixMilli(0))
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID != "7" || result.Stage != "validation" || !reflect.DeepEqual(result.Evidence, []string{"0", "false", "x,y"}) || result.SelfReport.BlockedReason != "12" || result.SelfReport.Summary != "false" {
		t.Fatal(result)
	}
}
func TestSourceNormalizeRetainsUnicodeSummary(t *testing.T) {
	summary := "hello 😀 世界"
	result, err := Normalize(map[string]any{"sessionId": "synthetic", "outcome": "noop", "summary": summary}, time.UnixMilli(0))
	if err != nil {
		t.Fatal(err)
	}
	if Object(result)["summary"] != summary {
		t.Fatal("unicode summary lost through outcome object projection")
	}
}
