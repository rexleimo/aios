// Package dates parses persisted timestamps using the Go standard library.
package dates

import (
	"os"
	"strings"
	"time"
)

const (
	minUnixMilli = -8640000000000000
	maxUnixMilli = 8640000000000000
)

var zonedLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999999Z0700",
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04Z07:00",
	"2006-01-02T15:04Z0700",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999Z0700",
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02 15:04:05Z0700",
	"2006-01-02 15:04Z07:00",
	"2006-01-02 15:04Z0700",
	time.RFC1123Z,
	time.RFC1123,
	time.RFC822Z,
	time.RFC822,
	time.RFC850,
	time.RubyDate,
	"Mon Jan 02 2006 15:04:05 GMT-0700",
	"Mon Jan 2 2006 15:04:05 GMT-0700",
	time.UnixDate,
	time.ANSIC,
}

var utcDateLayouts = []string{
	"2006-01-02Z",
	"2006-01-02",
	"2006-01",
}

var localLayouts = []string{
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"January 2, 2006 15:04:05",
	"January 2, 2006 15:04",
	"January 2, 2006",
	"Jan 2, 2006 15:04:05",
	"Jan 2, 2006 15:04",
	"Jan 2, 2006",
}

// Parse parses standard ISO-8601, RFC3339, RFC1123, and date-only timestamp
// strings into a UTC time.Time. Invalid calendar dates fail cleanly.
func Parse(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}

	normalized := normalizeISOMarkers(s)
	if t, ok := parseZoned(normalized); ok {
		return clampUTC(t)
	}
	if stripped, changed := stripTrailingComment(s); changed {
		if t, ok := parseZoned(stripped); ok {
			return clampUTC(t)
		}
	}
	for _, layout := range utcDateLayouts {
		if t, err := time.Parse(layout, normalized); err == nil {
			return clampUTC(t)
		}
	}
	loc := localLocation()
	for _, layout := range localLayouts {
		if t, err := time.ParseInLocation(layout, normalized, loc); err == nil {
			return clampUTC(t)
		}
	}
	return time.Time{}, false
}

func parseZoned(s string) (time.Time, bool) {
	if !validZoneOffset(s) {
		return time.Time{}, false
	}
	for _, layout := range zonedLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// validZoneOffset rejects out-of-range trailing numeric offsets (+24:00, +01:60)
// that Go's time.Parse otherwise normalizes silently.
func validZoneOffset(s string) bool {
	n := len(s)
	// ±HH:MM
	if n >= 6 && (s[n-6] == '+' || s[n-6] == '-') && s[n-3] == ':' &&
		isDigits(s[n-5:n-3]) && isDigits(s[n-2:n]) {
		h := twoDigits(s[n-5], s[n-4])
		m := twoDigits(s[n-2], s[n-1])
		return h <= 23 && m <= 59
	}
	// ±HHMM
	if n >= 5 && (s[n-5] == '+' || s[n-5] == '-') && isDigits(s[n-4:n]) {
		h := twoDigits(s[n-4], s[n-3])
		m := twoDigits(s[n-2], s[n-1])
		return h <= 23 && m <= 59
	}
	return true
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func twoDigits(a, b byte) int {
	return int(a-'0')*10 + int(b-'0')
}

func normalizeISOMarkers(s string) string {
	if len(s) < 11 || s[4] != '-' || s[7] != '-' {
		return s
	}
	if s[10] != 't' && s[len(s)-1] != 'z' {
		return s
	}
	b := []byte(s)
	if b[10] == 't' {
		b[10] = 'T'
	}
	if b[len(b)-1] == 'z' {
		b[len(b)-1] = 'Z'
	}
	return string(b)
}

func stripTrailingComment(s string) (string, bool) {
	if !strings.HasSuffix(s, ")") {
		return s, false
	}
	idx := strings.LastIndex(s, " (")
	if idx <= 0 {
		return s, false
	}
	return strings.TrimSpace(s[:idx]), true
}

func localLocation() *time.Location {
	if tz, set := os.LookupEnv("TZ"); set {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
		return time.UTC
	}
	return time.Local
}

func clampUTC(t time.Time) (time.Time, bool) {
	utc := t.UTC()
	ms := utc.UnixMilli()
	if ms < minUnixMilli || ms > maxUnixMilli {
		return time.Time{}, false
	}
	return utc, true
}
