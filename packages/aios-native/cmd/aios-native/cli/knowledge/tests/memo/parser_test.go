package memo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProductionParserAndHelp(t *testing.T) {
	h := setup(t)
	helpCases := [][]string{
		{},
		{"--help"},
		{"help"},
		{"add", "help", "irrelevant"},
		{"storage", "--help"},
		{"storage", "doctor", "help"},
		{"storage", "repair-locks", "-h"},
		{"--workspace"},
		{"--workspace="},
		{"x", "--", "--help"},
	}
	for _, args := range helpCases {
		r := h.mustRun(args...)
		if !strings.Contains(r.Out, "aios memo") {
			t.Fatalf("help argv=%q missing usage banner: %+v", args, r)
		}
	}

	okCases := [][]string{
		{"use", "  Some Space  "},
		{"use"},
		{"use", "--unknown", "A"},
		{"space", "LiSt", "ignored"},
		{"ignored", "--", "add", "after-delimiter", "--no-supersede-hint"},
		{"add", "raw", "--unknown=opaque", "--no-supersede-hint"},
		{"add", "raw", "--agent", "--unknown", "--no-supersede-hint"},
		{"add", "raw", "--semantic=true", "--no-supersede-hint"},
		{"ignored", "--", "add", "--agent", "--", "text after consumed delimiter"},
		{"add", "parseInt prefix", "--limit", "+2.7suffix", "--no-supersede-hint"},
		{"add", "unknown short flag", "-xyz", "--no-supersede-hint"},
		{"add", "repeated recognized flags", "--agent", "first", "--agent=last", "--no-supersede-hint"},
	}
	for _, args := range okCases {
		h.mustRun(args...)
	}

	errCases := []struct {
		args []string
		code string
		sub  string
	}{
		{[]string{"add", "before", "--", "discarded", "kept"}, "AIOS_MEMO_USAGE", "Unknown memo subcommand: discarded"},
		{[]string{"space", "bad"}, "AIOS_MEMO_USAGE", "Usage: memo space"},
		{[]string{"unknown"}, "AIOS_MEMO_USAGE", "Unknown memo subcommand: unknown"},
		{[]string{"add"}, "AIOS_MEMO_USAGE", "memo add requires text"},
		{[]string{"list", "--limit", "0"}, "AIOS_MEMO_USAGE", "--limit"},
		{[]string{"add", "x", "--valid-at", "invalid"}, "AIOS_MEMO_USAGE", "--valid-at"},
		{[]string{"list", "--as-of", "nonsense"}, "AIOS_MEMO_USAGE", "--as-of"},
		{[]string{"add", "--limit"}, "AIOS_MEMO_USAGE", "--limit"},
		{[]string{"list", "--agent"}, "AIOS_MEMO_USAGE", "--agent"},
	}
	for _, tc := range errCases {
		r := h.run(tc.args...)
		if r.Exit != 1 || r.ErrorCode != tc.code || !strings.Contains(r.Err, tc.sub) {
			t.Fatalf("argv=%q got %+v, want code=%q sub=%q", tc.args, r, tc.code, tc.sub)
		}
	}
}

func TestProductionCLIAndWorkspaceOverride(t *testing.T) {
	h := setup(t)
	h.mustRun("--help")
	if r := h.mustRun("use", "native"); !strings.Contains(r.Out, "Active space: native") {
		t.Fatalf("unexpected use output: %+v", r)
	}
	if r := h.mustRun("add", "production CLI fixture #stable", "--no-supersede-hint"); !strings.HasPrefix(r.Out, "Memo added: ") {
		t.Fatalf("unexpected add output: %+v", r)
	}
	h.mustRun("pin", "set", "rule")
	if r := h.mustRun("pin", "status"); !strings.Contains(r.Out, "pinned native: 5/") {
		t.Fatalf("unexpected pin status: %+v", r)
	}
	h.mustRun("checkpoint", "milestone")

	diagnostic := "memo add requires text\n\nRun: aios memo --help\n"
	missing := h.run("add")
	if missing.Exit != 1 || missing.Out != "" || missing.Err != diagnostic || missing.ErrorCode != "AIOS_MEMO_USAGE" {
		t.Fatalf("native frontend single-diagnostic contract: %+v", missing)
	}

	for _, arg := range []string{"--workspace", "--workspace="} {
		overrideRoot := filepath.Join(h.root, "override-"+strings.TrimPrefix(arg, "--workspace"))
		if err := os.MkdirAll(overrideRoot, 0755); err != nil {
			t.Fatal(err)
		}
		args := []string{"add", "workspace override", "--no-supersede-hint", arg}
		if arg == "--workspace" {
			args = append(args, overrideRoot)
		} else {
			args[len(args)-1] += overrideRoot
		}
		r := h.mustRun(args...)
		if !strings.HasPrefix(r.Out, "Memo added: ") {
			t.Fatalf("unexpected override output: %+v", r)
		}
		ev := rows(t, filepath.Join(overrideRoot, ".aios/memo/file/events.jsonl"))
		if len(ev) != 1 || ev[0]["text"] != "workspace override" {
			t.Fatalf("override workspace did not receive event: %v", ev)
		}
	}
}

func TestPublicRunWithoutNodeOnPath(t *testing.T) {
	h := setup(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestMemoChild$")
	cmd.Env = append(
		os.Environ(),
		"AIOS_MEMO_TEST_CHILD=1",
		"AIOS_MEMO_TEST_WORKSPACE="+h.root,
		`AIOS_MEMO_TEST_ARGS=["add","native without Node","--no-supersede-hint"]`,
		"PATH="+filepath.Join(h.home, "empty"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child: %v %s", err, out)
	}
	if !eventIDPattern.Match(out) || !strings.HasPrefix(string(out), "Memo added: ") {
		t.Fatalf("stdout %q", out)
	}
}
