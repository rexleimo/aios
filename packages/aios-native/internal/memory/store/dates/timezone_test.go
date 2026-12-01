package dates_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestTimezonePinnedVancouverNormalizeISO(t *testing.T) {
	t.Setenv("TZ", "America/Vancouver")
	t.Setenv("ZONEINFO", "")
	values := []string{"November 27 2026 12:00", "2026-11-27T12:00:00", "January 1 2099 12:00", "2099-01-01T12:00:00", "2026-11-27", "2026-11-27T12:00:00Z"}
	for i, want := range nodeDates(t, values) {
		if got := store.NormalizeISO(values[i]); got != want {
			t.Errorf("NormalizeISO(%q) = %q; want %q", values[i], got, want)
		}
	}
}

func TestTimezonePinnedVancouverFilterTemporal(t *testing.T) {
	t.Setenv("TZ", "America/Vancouver")
	t.Setenv("ZONEINFO", "")
	for _, c := range []struct{ validAt, asOf string }{
		{"November 27 2026 12:00", "2026-11-27T19:30:00Z"},
		{"2099-01-01T12:00:00", "2099-01-01T19:30:00Z"},
	} {
		rows := []store.Event{{"eventId": "vancouver-visible", "validAt": c.validAt, "ts": "2020-01-01T00:00:00Z", "scope": "project_shared"}}
		want := publicOracle(t, map[string]any{"action": "temporal", "events": rows, "asOf": c.asOf})
		if got := store.FilterTemporal(rows, c.asOf, false); !reflect.DeepEqual(got, want) {
			t.Errorf("FilterTemporal(validAt=%q, asOf=%q) = %#v; want %#v", c.validAt, c.asOf, got, want)
		}
	}
}

func withoutTimezoneOverrides(t *testing.T) {
	t.Helper()
	for _, name := range []string{"TZ", "ZONEINFO"} {
		t.Setenv(name, os.Getenv(name))
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTimezoneUnixDefaultVancouverNormalizeISO(t *testing.T) {
	withoutTimezoneOverrides(t)
	values := []string{"November 27 2026 12:00", "2026-11-27T12:00:00", "January 1 2099 12:00", "2099-01-01T12:00:00", "2026-11-27", "2026-11-27T12:00:00Z"}
	for i, want := range nodeDates(t, values) {
		if got := store.NormalizeISO(values[i]); got != want {
			t.Errorf("NormalizeISO(%q) = %q; want %q", values[i], got, want)
		}
	}
}

func TestTimezoneUnixDefaultVancouverFilterTemporal(t *testing.T) {
	withoutTimezoneOverrides(t)
	for _, c := range []struct{ validAt, asOf string }{
		{"November 27 2026 12:00", "2026-11-27T19:30:00Z"},
		{"2099-01-01T12:00:00", "2099-01-01T19:30:00Z"},
	} {
		rows := []store.Event{{"eventId": "vancouver-visible", "validAt": c.validAt, "ts": "2020-01-01T00:00:00Z", "scope": "project_shared"}}
		want := publicOracle(t, map[string]any{"action": "temporal", "events": rows, "asOf": c.asOf})
		if got := store.FilterTemporal(rows, c.asOf, false); !reflect.DeepEqual(got, want) {
			t.Errorf("FilterTemporal(validAt=%q, asOf=%q) = %#v; want %#v", c.validAt, c.asOf, got, want)
		}
	}
}

type followupDateCase struct {
	Zone  string `json:"zone,omitempty"`
	Value any    `json:"value"`
	Kind  string `json:"kind,omitempty"`
}

// The driver changes only test inputs; the oracle is the shipped public API.
func followupNodeDates(t *testing.T, cases []followupDateCase) []string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal("DATE_FOLLOWUP_INFRA:", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "scripts/lib/memory/memo/storage/govern/temporal.mjs")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("DATE_FOLLOWUP_INFRA: shipped oracle root missing")
		}
		root = parent
	}
	input, err := json.Marshal(cases)
	if err != nil {
		t.Fatal("DATE_FOLLOWUP_INFRA:", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `
import fs from 'node:fs'; import {pathToFileURL} from 'node:url';
const {normalizeIsoTimestamp} = await import(pathToFileURL(process.argv[1]));
const cases = JSON.parse(fs.readFileSync(0, 'utf8'));
console.log(JSON.stringify(cases.map(c => {
  if (c.zone) process.env.TZ = c.zone;
  const value = c.kind === 'nan' ? NaN : c.kind === 'positive-infinity' ? Infinity : c.kind === 'negative-infinity' ? -Infinity : c.value;
  return normalizeIsoTimestamp(value);
})));`, filepath.Join(root, "scripts/lib/memory/memo/storage/govern/temporal.mjs"))
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("DATE_FOLLOWUP_INFRA: shipped Node oracle: %v\n%s", err, output)
	}
	var result []string
	if err := json.Unmarshal(output, &result); err != nil || len(result) != len(cases) {
		t.Fatalf("DATE_FOLLOWUP_INFRA: oracle cardinality/decode: %v %s", err, output)
	}
	return result
}

func TestDateFollowupHistoricalNormalization(t *testing.T) {
	t.Setenv("TZ", "Africa/Accra")
	values := []followupDateCase{{Value: "1900-01-01T12:00:00"}, {Value: "January 1 1900 12:00"}}
	for i, want := range followupNodeDates(t, values) {
		if want != "1900-01-01T12:16:08.000Z" {
			t.Fatalf("DATE_FOLLOWUP_INFRA: Accra oracle changed: %s", want)
		}
		if got := store.NormalizeISO(values[i].Value); got != want {
			t.Errorf("DATE_FOLLOWUP_ASSERTION F1: NormalizeISO(%q)=%q want %q", values[i].Value, got, want)
		}
	}
}

func TestDateFollowupTemporalAccra(t *testing.T) {
	t.Setenv("TZ", "Africa/Accra")
	rows := []store.Event{{"eventId": "accra-cutoff", "validAt": "1900-01-01T12:00:00", "ts": "1800-01-01T00:00:00Z", "scope": "project_shared"}}
	want := publicOracle(t, map[string]any{"action": "temporal", "events": rows, "asOf": "1900-01-01T12:10:00Z"})
	if len(want) != 0 {
		t.Fatal("DATE_FOLLOWUP_INFRA: shipped Accra cutoff oracle changed", want)
	}
	if got := store.FilterTemporal(rows, "1900-01-01T12:10:00Z", false); len(got) != 0 {
		t.Errorf("DATE_FOLLOWUP_ASSERTION F1: historical fact wrongly included: %#v", got)
	}
}

func TestDateFollowupHostSelection(t *testing.T) {
	if os.Getenv("AIOS_DATE_FOLLOWUP_HOST_CHILD") == "1" {
		values := []string{"1900-01-01T12:00:00", "2026-01-01T12:00:00", "2026-06-01T12:00:00", "2026-10-25T01:30:00", "2026-11-27T12:00:00", "2027-03-28T01:30:00", "2400-02-29T12:00:00", "1900-01-01", "1900-01-01T12:00:00Z"}
		cases := make([]followupDateCase, len(values))
		for i, value := range values {
			cases[i].Value = value
		}
		want := followupNodeDates(t, cases)
		got := make([]string, len(values))
		for i, value := range values {
			got[i] = store.NormalizeISO(value)
			if got[i] != want[i] {
				t.Errorf("DATE_FOLLOWUP_ASSERTION F2: TZ=%q value=%q got=%q want=%q", os.Getenv("TZ"), value, got[i], want[i])
			}
		}
		raw, _ := json.Marshal(map[string]any{"zone": os.Getenv("TZ"), "hostClock": time.Now().UTC(), "values": values, "actual": got, "expected": want})
		t.Log("DATE_FOLLOWUP_HOST_OBSERVATION", string(raw))
		return
	}
	zones := strings.Fields("CET Cuba EET EST Eire GMT GMT0 HST Iran MET MST PRC ROC ROK UCT UTC W-SU WET Zulu :Eire Europe/Dublin")
	for _, zone := range zones {
		t.Run(zone, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDateFollowupHostSelection$", "-test.count=1", "-test.v")
			for _, value := range os.Environ() {
				if !strings.HasPrefix(value, "TZ=") && !strings.HasPrefix(value, "ZONEINFO=") && !strings.HasPrefix(value, "AIOS_DATE_FOLLOWUP_HOST_CHILD=") {
					cmd.Env = append(cmd.Env, value)
				}
			}
			cmd.Env = append(cmd.Env, "TZ="+zone, "ZONEINFO=", "AIOS_DATE_FOLLOWUP_HOST_CHILD=1")
			output, err := cmd.CombinedOutput()
			t.Logf("DATE_FOLLOWUP_CHILD TZ=%q\n%s", zone, output)
			if ctx.Err() != nil {
				t.Fatal("DATE_FOLLOWUP_INFRA: fresh host child timeout", ctx.Err())
			}
			if err != nil {
				t.Errorf("DATE_FOLLOWUP_ASSERTION F2: fresh process failed: %v", err)
			}
		})
	}
}

func TestDateFollowupCoercion(t *testing.T) {
	t.Setenv("TZ", "UTC")
	cases := []followupDateCase{{Value: 1e-7}, {Value: -1e-7}, {Value: 1e-6}, {Value: -1e-6}, {Value: 1e20}, {Value: 1e21}, {Value: math.Copysign(0, -1)}, {Value: nil}, {Value: false}, {Value: true}, {Value: ""}, {Value: []any{}}, {Value: []any{1e-7}}, {Value: []any{1}}, {Value: map[string]any{}}, {Kind: "nan"}, {Kind: "positive-infinity"}, {Kind: "negative-infinity"}}
	for i, want := range followupNodeDates(t, cases) {
		value := cases[i].Value
		switch cases[i].Kind {
		case "nan":
			value = math.NaN()
		case "positive-infinity":
			value = math.Inf(1)
		case "negative-infinity":
			value = math.Inf(-1)
		}
		if got := store.NormalizeISO(value); got != want {
			t.Errorf("DATE_FOLLOWUP_ASSERTION F3: input[%d]=%#v got=%q want=%q", i, value, got, want)
		}
	}
}

func TestDateFollowupWhitespace(t *testing.T) {
	t.Setenv("TZ", "UTC")
	cases := []followupDateCase{}
	for _, space := range []string{" ", "\t", "\n", "\r", "\u00a0", "\u1680", "\u2000", "\u200a", "\u2028", "\u2029", "\u202f", "\u205f", "\u3000", "\ufeff", "\u0085"} {
		for _, value := range []string{space + "2000-01-01" + space, "Jan" + space + "1 2000 12:00", "January" + space + "1 2000"} {
			cases = append(cases, followupDateCase{Value: value})
		}
	}
	for i, want := range followupNodeDates(t, cases) {
		if got := store.NormalizeISO(cases[i].Value); got != want {
			t.Errorf("DATE_FOLLOWUP_ASSERTION S1: input=%q got=%q want=%q", cases[i].Value, got, want)
		}
	}
}

func TestDateFollowupArchiveNames(t *testing.T) {
	// GREEN may change this setup path only when assets move, never the cases.
	archive, err := zip.OpenReader("zonerules/data/zoneinfo.zip")
	if err != nil {
		t.Fatal("DATE_FOLLOWUP_INFRA: archive setup", err)
	}
	defer archive.Close()
	if len(archive.File) != 598 {
		t.Fatal("DATE_FOLLOWUP_INFRA: archive name inventory changed", len(archive.File))
	}
	values := []string{"0001-01-01T12:00:00", "0000-02-29T12:00:00", "-000001-03-01T12:00:00", "1582-10-10T12:00:00", "1800-01-01T12:00:00", "1900-01-01T12:00:00", "1937-01-01T12:00:00", "1970-01-01T12:00:00", "2024-03-10T02:30:00", "2024-11-03T01:30:00", "2026-11-27T12:00:00", "2099-01-01T12:00:00", "2400-02-29T12:00:00"}
	cases := make([]followupDateCase, 0, 598*len(values))
	for _, file := range archive.File {
		for _, value := range values {
			cases = append(cases, followupDateCase{Zone: file.Name, Value: value})
		}
	}
	want := followupNodeDates(t, cases)
	for index, file := range archive.File {
		t.Run(file.Name, func(t *testing.T) {
			t.Setenv("TZ", file.Name)
			for i, value := range values {
				if got := store.NormalizeISO(value); got != want[index*len(values)+i] {
					t.Errorf("DATE_FOLLOWUP_ASSERTION F1: %s %s got=%s want=%s", file.Name, value, got, want[index*len(values)+i])
				}
			}
		})
	}
	t.Log(fmt.Sprintf("DATE_FOLLOWUP_COVERAGE names=598 inputs=%d", len(cases)))
}
