package dates_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func dateCorpus() []string {
	values := []string{
		"", "not a date", "December 31, 2099 23:59:59", "Dec 31 2099 11:59:59 PM",
		"Wed Dec 31 2099 23:59:59 GMT+0530 (India Standard Time)",
		"Thu, 31 Dec 2099 23:59:59 GMT", "Thursday, 31-Dec-99 23:59:59 UTC",
		"31 December 2099 23:59:59 PST", "2099 December 31 23:59:59 EST",
		"December 2099 31 23:59:59 UT", "December 31 (nested (comment)) 2099",
		"December 31 2099 (unclosed comment", "(anything) December 31 2099",
		"garbage before December 31 2099", "garbage31 December 2099",
		"December 31 2099 garbage", "December 31 2099 )", "December 31 2099 +",
		"December 31 2099 00:00 GMT-8", "December 31 2099 00:00 GMT+123",
		"December 31 2099 00:00 GMT+12:34", "December 31 2099 00:00 GMT+9999",
		"December 31 2099 00:00 GMT+12:", "December 31 2099 00:00 GMT+:30",
		"December 31 2099 00:00 GMT+12345", "December 31 2099 00:00 GMT+12:99",
		"December 31 2099 00:00 CET", "December 31 2099 0 PM", "December 31 2099 13:00 PM",
		"December 31 2099 11::30", "December 31 2099 11:.30", "December 31 2099 11:30.5",
		"December 31 2099 11:30:59.1234567890123", "December 31 2099 11:30:59.000000000123",
		"December 31 2099 11:30:59(comment)", "December 31 2099 11:30:59 (comment)",
		"December 31 2099 11:30:59Z", "December 31 2099 11:30:59GMT", "December 31 2099 24:00",
		"December 31 2099 24:01", "December 31 2099 23:60", "December 31 2099 23:59:60",
		"2024-02-30", "2023-02-29", "2024-04-31", "2024-01-32", "2024-13-01", "2024-00-01",
		"2024", "0000", "0001", "0099", "2024-02", "2024-2", "2024-2-3", "2024-02-3",
		"2024-02-03T04:05", "2024-02-03t04:05z", "2024-02-03T04:05:06.1+0530",
		"2024-02-03T04:05:06.000001Z", "2024-02-03T24:00:00.000Z", "2024-02-03T24:00:00.001Z",
		"2024-02-03T04:05:06+24:00", "2024-02-03T04:05:06+01:60", "2024-02-03T4:05Z",
		"2024-02-03T04:05Z trailing", "2024-02-03T04:05Z (comment)", "2024-02-03 4:5:6",
		"2024-02-03 04:05:06.1234", "2024-02-03 04:05:06 +2500", "2024-02-03Z",
		"+000000-01-01", "-000001-01-01T00:00Z", "-000000-01-01", "+100000-01-01T00:00Z",
		"+275760-09-13T00:00:00.000Z", "+275760-09-13T00:00:00.001Z",
		"-271821-04-20T00:00:00.000Z", "-271821-04-19T23:59:59.999Z",
		"275760/9/13 00:00 GMT", "275760/9/13 00:01 GMT", "999999999/1/1",
		"March 10 2024 02:30", "November 3 2024 01:30", "October 6 2024 02:15",
		"April 7 2024 01:45", "December 30 2011 12:00", "January 1 1900 00:00",
		"February 1 0001 00:00", "January 1 1800 00:00", "January 1 2100 00:00",
		"January 1 12000 00:00", "December 31 2099\x00ignored", "12/31/2099\u2028 23:59",
		"12/31/2099\u0085 23:59", "12/31/2099\ufeff 23:59", "12/31/2099\u00a0 23:59",
	}
	months := []string{"Jan", "February", "MARCH", "apr", "Mayday", "June", "Jul", "August", "Septe", "Oct", "November", "december"}
	for _, month := range months {
		for _, year := range []string{"0", "1", "12", "31", "49", "50", "99", "100", "2099"} {
			for _, date := range []string{month + " 28 " + year, "28-" + month + "-" + year, year + "/" + month + "/28", month + ", " + year + ", 28"} {
				for _, suffix := range []string{"", " 11:59:58.123 PM", " 24:00 GMT+05:30", " 23:59:59 EDT"} {
					values = append(values, date+suffix)
				}
			}
		}
	}
	for _, a := range []int{0, 1, 2, 12, 13, 28, 31, 32, 49, 50, 69, 70, 99, 100, 2099} {
		values = append(values, fmt.Sprint(a), fmt.Sprintf("%04d", a))
		for _, b := range []int{0, 1, 2, 12, 13, 28, 31, 32, 49, 50, 99} {
			for _, c := range []int{0, 1, 31, 49, 50, 99, 2099} {
				for _, sep := range []string{"/", "-", ",", ".", " "} {
					values = append(values, fmt.Sprintf("%d%s%d%s%d", a, sep, b, sep, c))
				}
			}
		}
	}
	for _, clock := range []string{"0:00", "00:00", "12:00", "13:00", "23:59:59", "24:00", "24:00:00.0001", "12::", "12::59", "12:34.", "12:34.5", "12:34:56.000000001234", "12:34:56.999999999999"} {
		for _, ampm := range []string{"", " AM", " PM", " am pm", " A.M."} {
			for _, zone := range []string{"", "Z", " GMT", " UTC-08", " +530", " GMT+05:30", " GMT-24:99", " GMT+0:59", " GMT+00000", " PST"} {
				values = append(values, "December 31 2099 "+clock+ampm+zone)
			}
		}
	}
	for _, year := range []string{"-271821", "-000001", "0000", "0001", "0099", "2024", "+010000", "+275760", "+999999"} {
		for _, date := range []string{"-01-01", "-02-29", "-04-31", "-09-13", "-12-31"} {
			for _, tail := range []string{"", "T00:00Z", "T00:00", "T24:00:00Z", "T23:59:59.999-2359", "T00:00:00+23:59", " 12:30 GMT"} {
				values = append(values, year+date+tail)
			}
		}
	}
	for _, hour := range []int{298261, 298262, 596523, 596524, 1193046, 1193047, 999999999} {
		for _, sign := range []string{"+", "-"} {
			values = append(values, fmt.Sprintf("December 31 2099 23:59 GMT%s%d:30", sign, hour))
		}
	}
	// 固定种子覆盖 tokenizer 状态交界，不把实现结果复制成期望值。
	rng := rand.New(rand.NewSource(799314))
	tokens := []string{"2099", "31", "12", "99", "0", "01", "0000", "Jan", "Dec", "GMT", "UTC", "Z", "pm", "T", "bad", ":", "::", ".", "/", "-", "+", ",", " ", "(ignored)", ")", "\x00"}
	for i := 0; i < 3000; i++ {
		var raw strings.Builder
		for n := rng.Intn(12) + 1; n > 0; n-- {
			raw.WriteString(tokens[rng.Intn(len(tokens))])
		}
		values = append(values, raw.String())
	}
	return values
}

func nodeDates(t *testing.T, values []string) []string {
	t.Helper()
	input, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `
import fs from 'node:fs';
const values = JSON.parse(fs.readFileSync(0, 'utf8'));
console.log(JSON.stringify(values.map(raw => {
  const value = String(raw || '').trim();
  const parsed = value ? new Date(value) : new Date(NaN);
  return Number.isNaN(parsed.getTime()) ? '' : parsed.toISOString();
})));`)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Node Date oracle: %v\n%s", err, output)
	}
	var result []string
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestV8DateDifferential(t *testing.T) {
	values := dateCorpus()
	for _, zone := range []string{"UTC", "America/New_York", "Europe/Berlin", "Australia/Lord_Howe", "Pacific/Apia", "Asia/Shanghai"} {
		t.Run(zone, func(t *testing.T) {
			t.Setenv("TZ", zone)
			want := nodeDates(t, values)
			mismatches := 0
			for i, raw := range values {
				if got := store.NormalizeISO(raw); got != want[i] {
					if mismatches < 20 {
						t.Errorf("%q: Go %q; Node %q", raw, got, want[i])
					}
					mismatches++
				}
			}
			t.Logf("TZ=%s corpus=%d mismatches=%d", zone, len(values), mismatches)
		})
	}
}

func TestLocalTimezoneWithoutTZOverride(t *testing.T) {
	before, exists := os.LookupEnv("TZ")
	if err := os.Unsetenv("TZ"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if exists {
			_ = os.Setenv("TZ", before)
		} else {
			_ = os.Unsetenv("TZ")
		}
	})
	values := []string{"December 31 2099 23:59:59", "2024-03-10T02:30", "2024-11-03T01:30", "January 1 1900 00:00", "July 1 1991 12:00"}
	for i, want := range nodeDates(t, values) {
		if got := store.NormalizeISO(values[i]); got != want {
			t.Fatalf("%q: Go %q; Node %q", values[i], got, want)
		}
	}
}

func TestNodeRenderedDateRoundTrips(t *testing.T) {
	for _, zone := range []string{"UTC", "America/New_York", "Australia/Lord_Howe", "Pacific/Apia", "Asia/Shanghai"} {
		t.Run(zone, func(t *testing.T) {
			t.Setenv("TZ", zone)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `
const dates = [-8640000000000000, -62167219200000, -2208988800000, -1, 0,
  1710055800000, 1730611800000, 4102444799000, 253402300800000, 8640000000000000];
console.log(JSON.stringify(dates.flatMap(ms => {
  const d = new Date(ms);
  return [d.toString(), d.toUTCString(), d.toISOString()];
})));`)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("rendered dates: %v\n%s", err, output)
			}
			var values []string
			if err := json.Unmarshal(output, &values); err != nil {
				t.Fatal(err)
			}
			for i, want := range nodeDates(t, values) {
				if got := store.NormalizeISO(values[i]); got != want {
					t.Errorf("%q: Go %q; Node %q", values[i], got, want)
				}
			}
			t.Logf("TZ=%s toString/UTCString/ISOString corpus=%d", zone, len(values))
		})
	}
}

func TestTZIdentifiers(t *testing.T) {
	values := []string{"January 1 2024 12:00", "July 1 2024 12:00", "March 10 2024 02:30", "November 3 2024 01:30"}
	zones := []string{"", "Invalid/Zone", "Etc/GMT+5", "US/Eastern", "EST", "CST", "PST", "GMT0", "UTC0", "GMT+5", ":America/New_York", "GMT+5:30:15", "GMT-123045", "GMT+2400", "GMT+1:2", "gmt+530"}
	zones = append(zones, strings.Fields("ACT AET AGT ART AST BET BST CAT CNT CST CTT EAT ECT IET IST JST MIT NET NST PLT PNT PRT PST SST VST EST MST HST CET EET MET WET")...)
	zones = append(zones, "UTC", "GMT", "America/New_York", "::America/New_York", ":Asia/Kolkata", "America/Los_Angeles", "Australia/Lord_Howe",
		"US/Pacific-New", "Canada/East-Saskatchewan", "EST5EDT", "CST6CDT", "PST8PDT", "EST5", "CST6", "PST8", "ACT-9:30", "AAA5", "AAA5BBB",
		"AAA5BBB,M3.2.0/2,M11.1.0/2", "EST5EDT,M4.1.0/2,M10.5.0/2", "CST6CDT,M3.1.0,M10.1.0", "<+03>-3", "<Foo>5", "XXX-5:30")
	for _, prefix := range []string{"GMT", "UTC", "gmt", "utc", "UT", "ABC"} {
		for _, offset := range []string{"+0", "-0", "+5", "-5", "+05", "+5:30", "-05:30", "+5:30:15", "+530", "+0530", "-123045", "+24", "+25", "+99", "+1:2", "+1:02", "+1:60", "+5junk"} {
			zones = append(zones, prefix+offset)
		}
	}
	zones = append(zones, "GMT5", "GMT05", "GMT005", "GMT0005", "GMT999", "GMT100", "GMT-99", "GMT+001", "GMT+099", "GMT+00000005",
		"GMT+5:00", "GMT-5:00", "ABC5:00", "ABC+05:00", "AB5", "A5", "abcd5", "abcdef5", "<ABC>5", "<AB>5", "<A>5", "<abcde>5", "<+03>3", "<123>5", "<a_b>5",
		"AAA+5BBB", "AAA5BBB0", "AAA+5 ", "AAA5\n", ":GMT+5", ":GMT+5:30", ":CST6", "::GMT+5")
	for _, zone := range []string{"America/New_York", "Asia/Kolkata", "Europe/Berlin", "Europe/Dublin", "Africa/Casablanca", "Australia/Sydney", "Australia/Lord_Howe", "Pacific/Apia"} {
		file := "/usr/share/zoneinfo/" + zone
		zones = append(zones, file, ":"+file)
	}
	seen := map[string]bool{}
	for _, zone := range zones {
		if seen[zone] {
			continue
		}
		seen[zone] = true
		t.Run(zone, func(t *testing.T) {
			t.Setenv("TZ", zone)
			for i, want := range nodeDates(t, values) {
				if got := store.NormalizeISO(values[i]); got != want {
					t.Errorf("%q: Go %q; Node %q", values[i], got, want)
				}
			}
		})
	}
}

func publicOracle(t *testing.T, options map[string]any) []store.Event {
	t.Helper()
	input, err := json.Marshal(options)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../tests/oracle.mjs")
	cmd.Stdin = bytes.NewReader(append(input, '\n'))
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("public temporal oracle: %v\n%s", err, output)
	}
	var result struct {
		Result []store.Event `json:"result"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	return result.Result
}

func sameRows(t *testing.T, got, want []store.Event) {
	t.Helper()
	a, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var x, y any
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	if !reflect.DeepEqual(x, y) {
		t.Fatalf("temporal mismatch\nGo: %s\nJS: %s", a, b)
	}
}

func TestLegacyDatesThroughBothStorageBackends(t *testing.T) {
	t.Setenv("TZ", "America/New_York")
	for _, backend := range []string{"file", "split"} {
		t.Run(backend, func(t *testing.T) {
			workspace := t.TempDir()
			env := map[string]string{"AIOS_HOME": filepath.Join(workspace, "home"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}
			s, err := store.Open(store.Config{Workspace: workspace, Env: env})
			if err != nil {
				t.Fatal(err)
			}
			rows := []store.Event{
				{"eventId": "future", "validAt": "December 31, 2099 23:59:59"},
				{"eventId": "future-zone", "validAt": "31-Dec-2099 11:59:59 PM PST"},
				{"eventId": "retired", "validAt": "Jan 1 2020", "invalidAt": "February 29 2024 11:30 PM EST"},
				{"eventId": "old", "validAt": "1/1/20"},
				{"eventId": "new", "validAt": "March 10 2024 02:30", "supersedes": []string{"old"}},
				{"eventId": "overlap", "validAt": "November 3 2024 01:30"},
				{"eventId": "bad", "validAt": "unrecognized date"},
			}
			var jsonl bytes.Buffer
			for i, row := range rows {
				row["schemaVersion"], row["seq"], row["kind"] = 1, i+1, "memo"
				row["ts"], row["text"], row["scope"] = "2020-01-01T00:00:00.000Z", "legacy date "+fmt.Sprint(row["eventId"]), "project_shared"
				data, err := json.Marshal(row)
				if err != nil {
					t.Fatal(err)
				}
				if backend == "file" {
					jsonl.Write(data)
					jsonl.WriteByte('\n')
				} else {
					file := filepath.Join(s.MemoRoot, "split", "events", "default", fmt.Sprintf("%012d.json", i+1))
					writeFixture(t, file, data)
				}
			}
			if backend == "file" {
				writeFixture(t, filepath.Join(s.MemoRoot, "file", "events.jsonl"), jsonl.Bytes())
			}
			got, err := s.Collect(context.Background(), backend, "default")
			if err != nil {
				t.Fatal(err)
			}
			want := publicOracle(t, map[string]any{"action": "collect", "workspaceRoot": workspace, "storage": backend, "space": "default", "env": env})
			sameRows(t, got, want)
			for _, at := range []string{"March 10 2024 01:59 EST", "March 10 2024 03:30 EDT", "November 3 2024 01:30 EDT", "December 31 2099 23:59:59"} {
				for _, include := range []bool{false, true} {
					want := publicOracle(t, map[string]any{"action": "temporal", "events": want, "asOf": at, "includeInvalid": include})
					sameRows(t, store.FilterTemporal(got, at, include), want)
				}
			}
			for _, row := range store.FilterTemporal(got, "January 1 2025", false) {
				if row["eventId"] == "future" || row["eventId"] == "future-zone" {
					t.Fatal("legacy future timestamp fell back to recording time", row)
				}
			}
		})
	}
}

func writeFixture(t *testing.T, file string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0644); err != nil {
		t.Fatal(err)
	}
}
