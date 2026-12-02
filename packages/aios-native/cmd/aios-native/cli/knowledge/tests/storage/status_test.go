package storage_test

import (
	"strings"
	"testing"
)

func TestStoragePublicStatus(t *testing.T) {
	for _, tc := range []struct {
		id         string
		args       []string
		config     string
		file       string
		split      string
		wantActive string
	}{
		{"default", []string{"storage"}, "", "", "", "Active: file"},
		{"explicit", []string{"storage", "status"}, "", "", "", "Active: file"},
		{"case-rest", []string{"storage", "StAtUs", "ignored"}, "", "", "", "Active: file"},
		{"blank-config", []string{"storage", "status"}, " \t\n", "", "", "Active: file"},
		{"bad-config", []string{"storage", "status"}, "{bad", first + "\n{bad\n", "{bad", "Active: file"},
		{"active-split", []string{"storage", "status"}, `{"active":"split"}`, first + "\n", second, "Active: split"},
		{"storage-alias", []string{"storage", "status"}, `{"storage":"file-stream"}`, first + "\n", "", "Active: file"},
		{"unsupported-config", []string{"storage", "status"}, `{"active":"sqlite"}`, "", "", "Active: file"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			h := newHarness(t)
			if tc.config != "" {
				h.put(configPath, tc.config)
			}
			if tc.file != "" {
				h.put(".aios/memo/file/events.jsonl", tc.file)
			}
			if tc.split != "" {
				h.put(".aios/memo/split/events/default/1.json", tc.split)
			}
			file, split := canonical(t, h.root, "file"), canonical(t, h.root, "split")
			got := h.mustCall(tc.args...)
			if !strings.Contains(got.Out, tc.wantActive) {
				t.Fatalf("id=%s expected %q in stdout, got %+v", tc.id, tc.wantActive, got)
			}
			unchanged(t, file, h.root, "file")
			unchanged(t, split, h.root, "split")
		})
	}
}

func TestStorageParser(t *testing.T) {
	for _, tc := range []struct {
		id       string
		args     []string
		wantExit int
		wantSub  string
	}{
		{"help", []string{"storage", "--help"}, 0, "aios memo storage"},
		{"doctor-help", []string{"storage", "doctor", "help"}, 0, "aios memo storage"},
		{"repair-help", []string{"storage", "repair-locks", "-h"}, 0, "aios memo storage"},
		{"use-help", []string{"storage", "use", "--help"}, 0, "aios memo storage"},
		{"rebuild-help", []string{"storage", "rebuild", "--help"}, 0, "aios memo storage"},
		{"use-missing", []string{"storage", "use"}, 1, "Usage: memo storage use"},
		{"target-invalid", []string{"storage", "use", "sqlite"}, 1, "storage must be one of: split, file"},
		{"target-joined", []string{"storage", "use", "file", "split"}, 1, "storage must be one of: split, file"},
		{"unknown", []string{"storage", "unknown"}, 1, "Unknown memo storage action"},
		{"action-not-trimmed", []string{"storage", " status "}, 1, "Unknown memo storage action"},
		{"delimiter", []string{"discarded", "--", "storage", "status"}, 0, "Active: file"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			h := newHarness(t)
			got := h.call(tc.args...)
			if got.Exit != tc.wantExit {
				t.Fatalf("id=%s got=%+v wantExit=%d", tc.id, got, tc.wantExit)
			}
			target := got.Out
			if tc.wantExit != 0 {
				target = got.Err
			}
			if !strings.Contains(target, tc.wantSub) {
				t.Fatalf("id=%s expected %q, got %+v", tc.id, tc.wantSub, got)
			}
		})
	}
}

func TestStorageInactiveNormalization(t *testing.T) {
	for _, action := range []string{"status", "rebuild", "doctor", "repair-locks"} {
		t.Run(action, func(t *testing.T) {
			h := newHarness(t)
			h.put(configPath, `{"active":"file"}`)
			h.put(".aios/memo/split/events/default/bad.json", `{"text":"bad","scope":"invalid"}`)
			got := h.call("storage", action)
			if got.Exit != 1 || !strings.Contains(got.Err, "memo scope must be one of:") {
				t.Fatalf("inactive normalization was swallowed: %+v", got)
			}
			if got.Out != "" {
				t.Fatal("printed report despite throwing preflight")
			}
		})
	}
}
