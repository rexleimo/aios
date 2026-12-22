package recall

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

// TestMemoSearchTenThousandLatency is an opt-in scale gate: run with
// AIOS_SCALE_TEST=1 go test ./internal/memory/recall -run TestMemoSearchTenThousandLatency -v
func TestMemoSearchTenThousandLatency(t *testing.T) {
	if os.Getenv("AIOS_SCALE_TEST") == "" {
		t.Skip("set AIOS_SCALE_TEST=1 to run the 10k memo latency gate")
	}
	root := t.TempDir()
	s, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_HOME": filepath.Join(root, "home")}})
	if err != nil {
		t.Fatal(err)
	}
	eventsPath := s.FileEventsPath()
	if err := os.MkdirAll(filepath.Dir(eventsPath), 0755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(eventsPath)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 10000; i++ {
		text := fmt.Sprintf("project memory note %d about release checklist and deployment", i)
		if i%10 == 0 {
			text += " alpha pipeline rollout"
		}
		ts := base.Add(time.Duration(i) * time.Second).Format("2006-01-02T15:04:05.000Z")
		row := map[string]any{
			"schemaVersion": 1,
			"eventId":       fmt.Sprintf("memo:default:scale-%06d", i),
			"storage":       "file",
			"space":         "default",
			"spaceKey":      "default",
			"ts":            ts,
			"role":          "user",
			"kind":          "memo",
			"text":          text,
			"refs":          []string{},
			"scope":         "project_shared",
			"agent":         "",
			"claimStatus":   "stored",
			"trustClass":    "model_generated",
			"provenance":    map[string]any{},
			"validAt":       ts,
			"seq":           i + 1,
		}
		encoded, _ := json.Marshal(row)
		if _, err := file.Write(append(encoded, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	startBuild := time.Now()
	if _, err := ListMemoEvents(ctx, s, "file", Options{Space: "default", Limit: 1}); err != nil {
		t.Fatal(err)
	}
	buildMs := float64(time.Since(startBuild).Microseconds()) / 1000
	latencies := make([]float64, 0, 30)
	for i := 0; i < 30; i++ {
		started := time.Now()
		rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "project alpha deployment", Limit: 5, Space: "default"}})
		if err != nil {
			t.Fatal(err)
		}
		latencies = append(latencies, float64(time.Since(started).Microseconds())/1000)
		if len(rows) == 0 {
			t.Fatal("expected matches")
		}
	}
	sort.Float64s(latencies)
	index := int(math.Ceil(0.95*float64(len(latencies)))) - 1
	p95 := latencies[index]
	t.Logf("10k warm build=%.2fms p95=%.2fms mean=%.2fms", buildMs, p95, average(latencies))
	if p95 >= 50 {
		t.Fatalf("p95 %.2fms exceeds 50ms gate", p95)
	}
}

func average(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}
