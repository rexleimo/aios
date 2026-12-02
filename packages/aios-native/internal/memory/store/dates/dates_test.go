package dates_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
)

func TestParseValidTimestamps(t *testing.T) {
	t.Setenv("TZ", "UTC")
	cases := []struct {
		raw  string
		want string
	}{
		{"2024-02-03T04:05:06Z", "2024-02-03T04:05:06.000Z"},
		{"2024-02-03T04:05:06.123Z", "2024-02-03T04:05:06.123Z"},
		{"2024-02-03T04:05:06.123456Z", "2024-02-03T04:05:06.123Z"},
		{"2024-02-03t04:05:06z", "2024-02-03T04:05:06.000Z"},
		{"2024-02-03T04:05Z", "2024-02-03T04:05:00.000Z"},
		{"2024-02-03t04:05z", "2024-02-03T04:05:00.000Z"},
		{"2024-02-03T04:05:06+02:00", "2024-02-03T02:05:06.000Z"},
		{"2024-02-03T04:05:06.5+0530", "2024-02-02T22:35:06.500Z"},
		{"2024-02-03 04:05:06Z", "2024-02-03T04:05:06.000Z"},
		{"2024-02-03 04:05:06+01:00", "2024-02-03T03:05:06.000Z"},
		{"2024-02-03", "2024-02-03T00:00:00.000Z"},
		{"2024-02-03Z", "2024-02-03T00:00:00.000Z"},
		{"2024-02-03z", "2024-02-03T00:00:00.000Z"},
		{"2026-01-01Z", "2026-01-01T00:00:00.000Z"},
		{"2024-02", "2024-02-01T00:00:00.000Z"},
		{"2024-02-29", "2024-02-29T00:00:00.000Z"},
		{"2024-02-03T04:05:06", "2024-02-03T04:05:06.000Z"},
		{"2024-02-03 04:05:06", "2024-02-03T04:05:06.000Z"},
		{"December 31, 2099 23:59:59", "2099-12-31T23:59:59.000Z"},
		{"Dec 31, 2099 23:59:59", "2099-12-31T23:59:59.000Z"},
		{"January 5, 2024", "2024-01-05T00:00:00.000Z"},
		{"  2024-02-03T04:05:06Z\t\n", "2024-02-03T04:05:06.000Z"},
		{"Mon, 01 Jan 2024 00:00:00 GMT", "2024-01-01T00:00:00.000Z"},
		{"Thu, 31 Dec 2099 23:59:59 GMT", "2099-12-31T23:59:59.000Z"},
		{"Wed, 31 Dec 2099 23:59:59 +0530", "2099-12-31T18:29:59.000Z"},
		{"Wed Dec 31 2099 23:59:59 GMT+0530 (India Standard Time)", "2099-12-31T18:29:59.000Z"},
		{"1970-01-01T00:00:00.000Z", "1970-01-01T00:00:00.000Z"},
	}
	for _, tc := range cases {
		got, ok := dates.Parse(tc.raw)
		if !ok {
			t.Errorf("Parse(%q) failed; want %s", tc.raw, tc.want)
			continue
		}
		if formatted := store.FormatISO(got); formatted != tc.want {
			t.Errorf("Parse(%q) = %q; want %q", tc.raw, formatted, tc.want)
		}
		if normalized := store.NormalizeISO(tc.raw); normalized != tc.want {
			t.Errorf("NormalizeISO(%q) = %q; want %q", tc.raw, normalized, tc.want)
		}
	}
}

func TestParseRejectsInvalidCalendarDatesAndJunk(t *testing.T) {
	t.Setenv("TZ", "UTC")
	invalid := []string{
		"",
		"   ",
		"not a date",
		"2024-02-30",
		"2024-02-31",
		"2023-02-29",
		"2024-04-31",
		"2024-01-32",
		"2024-13-01",
		"2024-00-01",
		"2024-01-02T24:00:00Z",
		"2024-01-02T23:60:00Z",
		"2024-01-02T23:59:60Z",
		"2024-02-03T04:05:06+24:00",
		"2024-02-03T04:05:06+01:60",
		"2024-02-03T04:05Z trailing",
		"1e-7",
		"42",
		"999999999/1/1",
	}
	for _, raw := range invalid {
		if got, ok := dates.Parse(raw); ok {
			t.Errorf("Parse(%q) unexpectedly succeeded: %v", raw, got)
		}
		if normalized := store.NormalizeISO(raw); normalized != "" {
			t.Errorf("NormalizeISO(%q) = %q; want empty", raw, normalized)
		}
	}
}

func TestLocalDatetimeRespectsTimezone(t *testing.T) {
	if _, err := time.LoadLocation("America/New_York"); err != nil {
		t.Skipf("system tzdata unavailable for America/New_York: %v", err)
	}
	t.Setenv("TZ", "America/New_York")

	// EST (UTC-5) in winter.
	winter, ok := dates.Parse("2024-01-15T12:00:00")
	if !ok {
		t.Fatal("failed to parse local winter timestamp")
	}
	if got := store.FormatISO(winter); got != "2024-01-15T17:00:00.000Z" {
		t.Fatalf("winter local = %q; want 2024-01-15T17:00:00.000Z", got)
	}

	// EDT (UTC-4) in summer.
	summer, ok := dates.Parse("2024-07-15T12:00:00")
	if !ok {
		t.Fatal("failed to parse local summer timestamp")
	}
	if got := store.FormatISO(summer); got != "2024-07-15T16:00:00.000Z" {
		t.Fatalf("summer local = %q; want 2024-07-15T16:00:00.000Z", got)
	}

	// Date-only stays UTC midnight regardless of TZ.
	dateOnly, ok := dates.Parse("2024-01-15")
	if !ok {
		t.Fatal("failed to parse date-only timestamp")
	}
	if got := store.FormatISO(dateOnly); got != "2024-01-15T00:00:00.000Z" {
		t.Fatalf("date-only = %q; want 2024-01-15T00:00:00.000Z", got)
	}
}

func TestTimezoneFallbackWhenUnrecognized(t *testing.T) {
	t.Setenv("TZ", "Invalid/NonExistent_Zone")
	got, ok := dates.Parse("2024-06-01T12:00:00")
	if !ok {
		t.Fatal("failed to parse local timestamp with fallback TZ")
	}
	if formatted := store.FormatISO(got); formatted != "2024-06-01T12:00:00.000Z" {
		t.Fatalf("unrecognized TZ fallback = %q; want UTC 2024-06-01T12:00:00.000Z", formatted)
	}
}

func TestNormalizeISOCoercion(t *testing.T) {
	t.Setenv("TZ", "UTC")
	for _, v := range []any{nil, false, true, "", 0, 1e-7, []any{}, map[string]any{}} {
		if got := store.NormalizeISO(v); got != "" {
			t.Errorf("NormalizeISO(%#v) = %q; want empty", v, got)
		}
	}
}

func TestTemporalFilteringWithStandardTimestamps(t *testing.T) {
	t.Setenv("TZ", "UTC")
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			workspace := t.TempDir()
			env := map[string]string{"AIOS_HOME": filepath.Join(workspace, "home"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}
			s, err := store.Open(store.Config{Workspace: workspace, Env: env})
			if err != nil {
				t.Fatal(err)
			}
			rows := []store.Event{
				{"eventId": "future", "validAt": "2099-12-31T23:59:59Z"},
				{"eventId": "old", "validAt": "2020-01-01T00:00:00Z"},
				{"eventId": "new", "validAt": "2024-03-10T02:30:00Z", "supersedes": []string{"old"}},
				{"eventId": "bad", "validAt": "not-a-date"},
			}
			var jsonl []byte
			for i, row := range rows {
				row["schemaVersion"], row["seq"], row["kind"] = 1, i+1, "memo"
				row["ts"], row["text"], row["scope"] = "2020-01-01T00:00:00.000Z", "ts "+row["eventId"].(string), "project_shared"
				data, err := json.Marshal(row)
				if err != nil {
					t.Fatal(err)
				}
				if backend == "file" {
					jsonl = append(jsonl, data...)
					jsonl = append(jsonl, '\n')
				} else {
					file := filepath.Join(s.MemoRoot, "split", "events", "default", "00000000000"+string(rune('1'+i))+".json")
					if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, data, 0644); err != nil {
						t.Fatal(err)
					}
				}
			}
			if backend == "file" {
				file := filepath.Join(s.MemoRoot, "file", "events.jsonl")
				if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, jsonl, 0644); err != nil {
					t.Fatal(err)
				}
			}
			collected, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			visible := store.FilterTemporal(collected, "2025-01-01T00:00:00Z", false)
			ids := map[string]bool{}
			for _, row := range visible {
				ids[row["eventId"].(string)] = true
			}
			if ids["future"] {
				t.Fatal("future event should not be visible asOf 2025-01-01")
			}
			if ids["old"] {
				t.Fatal("superseded old event should not be visible asOf 2025-01-01")
			}
			if !ids["new"] {
				t.Fatal("new event should be visible asOf 2025-01-01")
			}
			if !ids["bad"] {
				t.Fatal("event with invalid validAt falls back to ts 2020-01-01 and should be visible")
			}
			// Explicit invalidAt on in-memory events filters out retired facts.
			direct := store.FilterTemporal([]store.Event{
				{"eventId": "retired", "validAt": "2020-01-01", "invalidAt": "2024-02-29T23:30:00Z", "ts": "2020-01-01T00:00:00Z", "scope": "project_shared"},
			}, "2025-01-01T00:00:00Z", false)
			if len(direct) != 0 {
				t.Fatalf("retired event should be excluded asOf 2025-01-01, got %#v", direct)
			}
		})
	}
}
