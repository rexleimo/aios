package storage_test

import (
	"strings"
	"testing"
)

func TestStoragePublicStatus(t *testing.T) {
	for _, tc := range []struct {
		id     string
		args   []string
		config string
		file   string
		split  string
	}{
		{"default", []string{"storage"}, "", "", ""},
		{"explicit", []string{"storage", "status"}, "", "", ""},
		{"case-rest", []string{"storage", "StAtUs", "ignored"}, "", "", ""},
		{"blank-config", []string{"storage", "status"}, " \t\n", "", ""},
		{"bad-config", []string{"storage", "status"}, "{bad", first + "\n{bad\n", "{bad"},
		{"active-split", []string{"storage", "status"}, `{"active":"split"}`, first + "\n", second},
		{"storage-alias", []string{"storage", "status"}, `{"storage":"file-stream"}`, first + "\n", ""},
		{"unsupported-config", []string{"storage", "status"}, `{"active":"sqlite"}`, "", ""},
	} {
		t.Run(tc.id, func(t *testing.T) {
			p := newPair(t)
			if tc.config != "" {
				p.put(configPath, tc.config)
			}
			if tc.file != "" {
				p.put(".aios/memo/file/events.jsonl", tc.file)
			}
			if tc.split != "" {
				p.put(".aios/memo/split/events/default/1.json", tc.split)
			}
			file, split := canonical(t, p.native, "file"), canonical(t, p.native, "split")
			want, got := p.compare(tc.args...)
			if want.Exit != 0 || got.Exit != 0 {
				t.Fatal("status unexpectedly failed")
			}
			unchanged(t, file, p.native, "file")
			unchanged(t, split, p.native, "split")
		})
	}
}
func TestStorageParser(t *testing.T) {
	for _, tc := range []struct {
		id   string
		args []string
	}{
		{"help", []string{"storage", "--help"}}, {"doctor-help", []string{"storage", "doctor", "help"}}, {"repair-help", []string{"storage", "repair-locks", "-h"}},
		{"use-help", []string{"storage", "use", "--help"}}, {"rebuild-help", []string{"storage", "rebuild", "--help"}},
		{"use-missing", []string{"storage", "use"}}, {"target-invalid", []string{"storage", "use", "sqlite"}}, {"target-joined", []string{"storage", "use", "file", "split"}},
		{"unknown", []string{"storage", "unknown"}}, {"action-not-trimmed", []string{"storage", " status "}}, {"delimiter", []string{"discarded", "--", "storage", "status"}},
	} {
		t.Run(tc.id, func(t *testing.T) { p := newPair(t); p.compare(tc.args...) })
	}
}
func TestStorageInactiveNormalization(t *testing.T) {
	for _, action := range []string{"status", "rebuild", "doctor", "repair-locks"} {
		t.Run(action, func(t *testing.T) {
			p := newPair(t)
			p.put(configPath, `{"active":"file"}`)
			p.put(".aios/memo/split/events/default/bad.json", `{"text":"bad","scope":"invalid"}`)
			want, got := p.compare("storage", action)
			if got.Exit != 1 || want.Exit != 1 || !strings.Contains(got.Err, "memo scope must be one of:") {
				t.Fatal("inactive normalization was swallowed")
			}
			if got.Out != "" {
				t.Fatal("printed report despite throwing preflight")
			}
		})
	}
}
