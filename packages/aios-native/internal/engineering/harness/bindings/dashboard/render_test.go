package dashboard_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings/dashboard"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestHTMLMatchesOriginalPublicSourceIncludingEscapingAndUTF16(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "route-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	expected := fixture.Get("dashboard").Get("expectedHTML").Text
	if expected == "" {
		t.Fatal("actual original source HTML fixture required")
	}
	if actual := dashboard.Render(fixture.Get("dashboard").Get("data")); actual != expected {
		i := 0
		for i < len(actual) && i < len(expected) && actual[i] == expected[i] {
			i++
		}
		t.Fatalf("original source HTML mismatch at %d\nactual=%q\nsource=%q", i, actual[max(0, i-50):min(len(actual), i+180)], expected[max(0, i-50):min(len(expected), i+180)])
	}
}
