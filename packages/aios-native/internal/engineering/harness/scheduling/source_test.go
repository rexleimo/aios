package scheduling

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"reflect"
	"testing"
	"time"
)

func TestSourceStringCoercionPreservesDeclaredJsonValues(t *testing.T) {
	result, err := Normalize(map[string]any{"sessionId": float64(7), "outcome": "success", "stage": "\ufeffVALIDATION\ufeff", "evidence": []any{float64(0), false, []any{"x", "y"}, nil}, "selfReport": map[string]any{"progressMade": true, "blockedReason": 12, "summary": false}}, time.UnixMilli(0))
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID != "7" || result.Stage != "validation" || !reflect.DeepEqual(result.Evidence, []string{"0", "false", "x,y"}) || result.SelfReport.BlockedReason != "12" || result.SelfReport.Summary != "false" {
		t.Fatal(result)
	}
}
func TestSourceNormalizeRetainsUtf16AndRejectsFailedObjectCoercion(t *testing.T) {
	lone := text16.FromUnits([]uint16{0xd800})
	result, err := Normalize(map[string]any{"sessionId": "synthetic", "outcome": "noop", "summary": lone}, time.UnixMilli(0))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(text16.Units(Object(result)["summary"].(string)), []uint16{0xd800}) {
		t.Fatal("lone surrogate lost through outcome object projection")
	}
	if _, err = Normalize(map[string]any{"sessionId": "synthetic", "outcome": "noop", "summary": map[string]any{"toString": 7}}, time.UnixMilli(0)); err == nil {
		t.Fatal("source ToPrimitive rejection hidden")
	}
}
