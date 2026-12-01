package standards_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestStandardsPublicCommand(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		configured, wide, tracked bool
		args                      []string
	}{
		{"non-git", false, false, false, []string{"--rule", "directoryEntries", "--json"}},
		{"help", false, false, true, []string{"--help"}},
		{"unknown-rule", false, false, true, []string{"--rule", "not-a-rule"}},
		{"configured-clean", true, false, true, []string{"check", "--rule", "directoryEntries", "--json"}},
		{"configured-violation", true, true, true, []string{"--rule", "directoryEntries", "--json"}},
		{"advisory-stock", false, true, true, []string{"--rule", "directoryEntries"}},
		{"strict-stock", false, true, true, []string{"--rule", "directoryEntries", "--strict"}},
		{"positional-forwarding", true, false, true, []string{"help", "--rule", "fileLines", "--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, tc.configured, tc.wide, tc.tracked)
			compare(t, root, tc.args)
		})
	}
}

func TestStandardsMalformedConfiguration(t *testing.T) {
	root := fixture(t, true, false, true)
	write(t, filepath.Join(root, "config", "standards.json"), `{"budget":{}}`)
	compare(t, root, []string{"--rule", "directoryEntries"})
}

func TestStandardsExplicitRelativeRoot(t *testing.T) {
	root := fixture(t, true, false, true)
	compare(t, root, []string{"--root", ".", "--rule", "directoryEntries", "--json"})
}

type unreadInput struct{ t *testing.T }

func (input unreadInput) Read([]byte) (int, error) {
	input.t.Error("noninteractive standards command read borrowed stdin")
	return 0, nil
}

func TestStandardsDoesNotReadBorrowedInput(t *testing.T) {
	root := fixture(t, false, false, false)
	args := []string{"--rule", "directoryEntries", "--json"}
	want := oracle(t, root, args)
	got := native(context.Background(), args, unreadInput{t})
	if got != want {
		t.Fatalf("want %#v, got %#v", want, got)
	}
}

func TestStandardsLargePublicOutput(t *testing.T) {
	root := fixture(t, true, false, true)
	write(t, filepath.Join(root, "config", "standards.json"), `{"budgets":{"fileLines":1}}`)
	for i := 0; i < 220; i++ {
		name := fmt.Sprintf("%03d-%s.mjs", i, strings.Repeat("output", 24))
		write(t, filepath.Join(root, "src", name), "export const first = 1;\nexport const second = 2;\n")
	}
	git(t, root, "add", "-A")
	args := []string{"--rule", "fileLines", "--json"}
	want := oracle(t, root, args)
	if len(want.Out) <= 64*1024 {
		t.Fatalf("large-output fixture did not exceed diagnostic buffer: %d", len(want.Out))
	}
	got := native(context.Background(), args, nil)
	if got != want {
		t.Fatalf("large output differs: want code=%d bytes=%d, got code=%d bytes=%d stderr=%q", want.Code, len(want.Out), got.Code, len(got.Out), got.Err)
	}
}
