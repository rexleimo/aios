package zonerules

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates/zonerules/generate/resource"
)

func sourceModel(t *testing.T) *resource.Model {
	t.Helper()
	raw, err := os.ReadFile("data/zoneinfo64.txt")
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func members() map[string]bool {
	out := make(map[string]bool)
	for name := range archive().files {
		out[name] = true
	}
	return out
}
func memberData(t *testing.T, name string) []byte {
	t.Helper()
	reader, err := archive().files[name].Open()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	return raw
}
func expectPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("invalid immutable data did not panic")
		}
	}()
	fn()
}

func TestDateFollowupProjectionSourceContract(t *testing.T) {
	m := sourceModel(t)
	mapping, epochs, err := m.Project(members())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Names) != 639 || len(mapping) != 598 || len(epochs) != 19 {
		t.Fatal("source cardinality")
	}
	if !reflect.DeepEqual(mapping, projection().mapping) {
		t.Fatal("complete source projection differs")
	}
	for name, rows := range epochs {
		for i, row := range rows {
			if got := projection().epochs[name][i]; got.At != row.At || got.Raw != row.Raw {
				t.Fatalf("%s: raw epoch %d", name, i)
			}
		}
	}
	for _, item := range []struct{ file, hash string }{{"zoneinfo64.txt", resource.SourceSHA256}, {"ICU-LICENSE", resource.LicenseSHA256}, {"zoneinfo.zip", resource.ArchiveSHA256}} {
		raw, err := os.ReadFile("data/" + item.file)
		if err != nil {
			t.Fatal(err)
		}
		if err = resource.Authenticate(raw, item.hash); err != nil {
			t.Fatal(item.file, err)
		}
	}
}

func TestDateFollowupProjectionRejectsCorruption(t *testing.T) {
	for _, field := range []string{"mapping", "epochs", "source", "license"} {
		t.Run(field, func(t *testing.T) {
			mapping, epochs := bytes.Clone(mappingData), bytes.Clone(epochsData)
			switch field {
			case "mapping":
				mapping[len(mapping)/2] ^= 1
			case "epochs":
				epochs[len(epochs)/2] ^= 1
			default:
				file, want := "zoneinfo64.txt", resource.SourceSHA256
				if field == "license" {
					file, want = "ICU-LICENSE", resource.LicenseSHA256
				}
				raw, err := os.ReadFile("data/" + file)
				if err != nil {
					t.Fatal(err)
				}
				raw[0] ^= 1
				if resource.Authenticate(raw, want) == nil {
					t.Fatal("corruption admitted")
				}
				return
			}
			bad := lazyProjection(func() map[string]*zip.File { return archive().files }, mapping, epochs)
			expectPanic(t, func() { bad() })
		})
	}
	// A member parser failure must also panic rather than return a fallback signal.
	var raw bytes.Buffer
	w := zip.NewWriter(&raw)
	entry, err := w.Create("bad")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = entry.Write([]byte("not TZif")); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(raw.Bytes()), int64(raw.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]*zip.File)
	for name, file := range archive().files {
		files[name] = file
	}
	files["Africa/Abidjan"] = r.File[0]
	c := &catalog{files: files, locations: make(map[string]*time.Location)}
	expectPanic(t, func() { c.load("Africa/Accra", projection) })
}

func TestDateFollowupProjectionRejectsMissingTarget(t *testing.T) {
	files := make(map[string]*zip.File)
	for name, file := range archive().files {
		files[name] = file
	}
	files["not-a-member"] = files["Africa/Abidjan"]
	delete(files, "Africa/Abidjan")
	if err := projection().validate(files); err == nil || !strings.Contains(err.Error(), "member/target") {
		t.Fatalf("missing target not independently rejected: %v", err)
	}
	admitted := members()
	delete(admitted, "Africa/Abidjan")
	admitted["not-a-member"] = true
	if _, _, err := sourceModel(t).Project(admitted); err == nil {
		t.Fatal("unknown admitted identity/target accepted")
	}
}

func TestDateFollowupProjectionRejectsInvalidAlias(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*resource.Model)
	}{
		{"duplicate-name", func(m *resource.Model) { m.Names[1] = m.Names[0] }},
		{"index-range", func(m *resource.Model) { *m.Zones[0].Alias = 639 }},
		{"alias-cycle", func(m *resource.Model) { *m.Zones[0].Alias = 0 }},
		{"indirect-alias", func(m *resource.Model) { *m.Zones[0].Alias = 1 }},
		{"type-map-length", func(m *resource.Model) { m.Zones[5].Types = nil }},
		{"type-index-range", func(m *resource.Model) { m.Zones[5].Types[0] = 255 }},
		{"nonmonotonic-transition", func(m *resource.Model) { m.Zones[8].Trans[1] = m.Zones[8].Trans[0] }},
		{"final-rule", func(m *resource.Model) { m.Zones[18].FinalRule = "absent" }},
		{"rule-schema", func(m *resource.Model) { m.Rules["EU"][4] = 3 }},
		{"source-links", func(m *resource.Model) { m.Zones[5].Links[0] = 6 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := sourceModel(t)
			test.change(m)
			if m.Validate() == nil {
				t.Fatal("invalid source model accepted")
			}
		})
	}
	for _, raw := range []string{"zoneinfo64:table(nofallback) { bad:int { 1 } } trailing", "x { y:bin { \"00\" }", "x { y:int { 1.5 } }"} {
		if _, err := resource.Decode([]byte(raw)); err == nil {
			t.Fatal("invalid resource syntax accepted")
		}
	}
}

func TestDateFollowupProjectionIdentityAndNonmembers(t *testing.T) {
	m := sourceModel(t)
	admitted := members()
	extra := 0
	for _, name := range m.Names {
		if !admitted[name] {
			extra++
			if loc, ok := Load(name); ok || loc != nil {
				t.Fatalf("ICU-only %s was admitted", name)
			}
		}
	}
	if extra != 41 {
		t.Fatalf("extra identities: %d", extra)
	}
	for name := range admitted {
		a, ok := Load(name)
		b, found := Load(name)
		if !ok || !found || a != b || a.String() != name {
			t.Fatal("identity/cache", name)
		}
	}
	a, _ := Load("Africa/Accra")
	b, _ := Load("Africa/Abidjan")
	if a == b {
		t.Fatal("rule projection collapsed requested identities")
	}
	for _, name := range []string{"africa/Accra", "../Africa/Accra", "/etc/localtime", "GMT+05:30"} {
		if _, ok := Load(name); ok {
			t.Fatal("nonmember", name)
		}
	}
}

type clockQuery struct {
	Name   string   `json:"name"`
	At     int64    `json:"hostClockUnixMillis"`
	Raw    int      `json:"expectedRawSeconds"`
	Parsed []string `json:"parsedDates"`
}

func clockQueries(t *testing.T) []clockQuery {
	t.Helper()
	if file := os.Getenv("AIOS_DATE_FOLLOWUP_PROJECTION_FIXTURE"); file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var fixture struct {
			Queries []clockQuery `json:"hostClockQueries"`
		}
		if err = json.Unmarshal(raw, &fixture); err != nil {
			t.Fatal(err)
		}
		if len(fixture.Queries) != 192 {
			t.Fatal("clock golden inventory")
		}
		return fixture.Queries
	}
	_, epochs, err := sourceModel(t).Project(members())
	if err != nil {
		t.Fatal(err)
	}
	queries := []clockQuery{}
	for name, rows := range epochs {
		for _, row := range rows {
			for _, delta := range []int64{-1, 0, 1} {
				ms := row.At*1000 + delta
				want := rows[0].Raw
				for _, epoch := range rows {
					if ms < epoch.At*1000 {
						break
					}
					want = epoch.Raw
				}
				queries = append(queries, clockQuery{Name: name, At: ms, Raw: want, Parsed: []string{"0001-01-01T12:00:00", "1900-01-01T12:00:00", "2026-11-27T12:00:00", "2400-02-29T12:00:00"}})
			}
		}
	}
	if len(queries) != 192 {
		t.Fatal("source clock inventory")
	}
	return queries
}

func TestDateFollowupRawOffsetEpochs(t *testing.T) {
	for _, query := range clockQueries(t) {
		got, ok := nominalRaw(query.Name, time.UnixMilli(query.At))
		if !ok || got != query.Raw {
			t.Fatalf("%s hostClock %d: %d want %d", query.Name, query.At, got, query.Raw)
		}
	}
	got, err := resource.WideTimes([]int64{-1, 2147483647, 0, -2147483648, 1, 0})
	if err != nil || !reflect.DeepEqual(got, []int64{-2147483649, 2147483648, 4294967296}) {
		t.Fatal("signed high/unsigned low", got, err)
	}
	if _, err = resource.WideTimes([]int64{0}); err == nil {
		t.Fatal("unpaired words")
	}
	z := resource.Zone{Offsets: []int64{0, 0, 3600, 0}, Types: []byte{1}, Trans: []int64{0}, FinalRule: "EU", FinalYear: 2000, FinalRaw: 7200}
	rows, err := z.Epochs()
	if err != nil || rows[len(rows)-1].Raw != 7200 || rows[len(rows)-1].At != 946684800 {
		t.Fatal("final raw epoch", rows, err)
	}
}

func TestDateFollowupLazyProjectionValidation(t *testing.T) {
	called := 0
	bad := bytes.Clone(mappingData)
	bad[0] ^= 1
	lazy := lazyProjection(func() map[string]*zip.File { called++; return archive().files }, bad, epochsData)
	c := &catalog{files: archive().files, locations: make(map[string]*time.Location)}
	if called != 0 {
		t.Fatal("eager projection initialization")
	}
	if loc, ok := c.load("not-a-member", lazy); ok || loc != nil || called != 0 {
		t.Fatal("nonmember initialized rules")
	}
	expectPanic(t, func() { c.load("Africa/Accra", lazy) })
	expectPanic(t, func() { c.load("Africa/Accra", lazy) })
	if called != 1 || len(c.locations) != 0 {
		t.Fatal("panic not cached or bad Location retained")
	}
}

func TestDateFollowupHostClockSeparation(t *testing.T) {
	for _, query := range clockQueries(t) {
		clock := time.UnixMilli(query.At)
		host := memberData(t, query.Name)
		loc := shortLocation(query.Name, clock, host)
		for _, date := range query.Parsed {
			wall, err := time.Parse("2006-01-02T15:04:05", date)
			if err != nil {
				t.Fatal(err)
			}
			if loc != nil {
				_, a := wall.In(loc).Zone()
				_, b := clock.In(loc).Zone()
				if a != b {
					t.Fatal("parsed wall date changed fixed host bias")
				}
			}
			if got, ok := nominalRaw(query.Name, clock); !ok || got != query.Raw {
				t.Fatal("wall date contaminated host epoch")
			}
		}
	}
	for _, date := range []string{"2026-01-01", "2026-07-01"} {
		clock, _ := time.Parse("2006-01-02", date)
		loc := shortLocation("Eire", clock, memberData(t, "Eire"))
		if loc == nil {
			t.Fatal("Eire mismatch lost")
		}
		_, offset := clock.In(loc).Zone()
		if offset != 3600 {
			t.Fatal("Eire host standard", offset)
		}
	}
	if shortLocation("Europe/Dublin", time.Now(), memberData(t, "Eire")) != nil || shortLocation("Eire", time.Now(), []byte("bad")) != nil {
		t.Fatal("long identity/unresolved host bypassed existing fallback")
	}
}

func TestDateFollowupProjectionCacheRace(t *testing.T) {
	var group sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for name := range members() {
				a, ok := Load(name)
				b, found := Load(name)
				if !ok || !found || a != b || a.String() != name {
					t.Errorf("identity cache %s", name)
				}
			}
		}()
	}
	group.Wait()
}
