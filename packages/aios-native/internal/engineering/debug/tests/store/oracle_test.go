package store_test

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIndependentSourceComparisons(t *testing.T) {
	b, e := os.ReadFile("oracle.json")
	if e != nil {
		t.Fatal(e)
	}
	cases := parse(t, b).Get("cases")
	for _, original := range cases.Items {
		t.Run(original.Get("id").Text, func(t *testing.T) {
			temp := t.TempDir()
			data, workspace := filepath.Join(temp, "synthetic-debug-store"), filepath.Join(temp, "synthetic-debug-workspace")
			seed(t, original, data, workspace)
			c := replace(original, data, workspace)
			fs := faultFiles{root: data, faults: c.Get("faults")}
			s := storage.New(storage.Config{DataDir: data, Files: fs, Now: func() time.Time { return time.UnixMilli(1793534400000).UTC() }, UUID: func() string { return "00000000-0000-4000-8000-000000000001" }})
			defer s.Close()
			h := wire.Handler{Store: s}
			for _, step := range c.Get("before").Items {
				_, e := invoke(s, h, step.Get("method").Text, step.Get("args"))
				if e != nil {
					t.Fatal(e)
				}
			}
			v, e := invoke(s, h, c.Get("method").Text, c.Get("args"))
			expected := c.Get("expected")
			if encoded(outcome(v, e)) != encoded(expected) {
				t.Fatalf("actual=%s\nsource=%s", encoded(outcome(v, e)), encoded(expected))
			}
			for _, step := range c.Get("after").Items {
				v, e = invoke(s, h, step.Get("method").Text, step.Get("args"))
				if encoded(outcome(v, e)) != encoded(step.Get("expected")) {
					t.Fatalf("after actual=%s\nsource=%s", encoded(outcome(v, e)), encoded(step.Get("expected")))
				}
			}
		})
	}
}
