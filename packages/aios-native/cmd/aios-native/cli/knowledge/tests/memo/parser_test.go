package memo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestProductionParserAndHelp(t *testing.T) {
	p := setup(t)
	for _, args := range [][]string{
		{}, {"--help"}, {"help"}, {"add", "help", "irrelevant"}, {"storage", "--help"}, {"storage", "doctor", "help"}, {"storage", "repair-locks", "-h"}, {"--workspace"}, {"--workspace="}, {"x", "--", "--help"},
		{"use", "  Some Space  "}, {"use"}, {"use", "--unknown", "A"}, {"space", "LiSt", "ignored"}, {"space", "bad"}, {"unknown"},
		{"add"}, {"list", "--limit", "0"}, {"add", "x", "--valid-at", "invalid"}, {"list", "--as-of", "nonsense"},
		{"add", "--limit"}, {"list", "--agent"}, {"add", "before", "--", "discarded", "kept"},
		{"ignored", "--", "add", "after-delimiter", "--no-supersede-hint"},
		{"add", "raw", "--unknown=opaque", "--no-supersede-hint"},
		{"add", "raw", "--agent", "--unknown", "--no-supersede-hint"},
		{"add", "raw", "--semantic=true", "--no-supersede-hint"},
		{"ignored", "--", "add", "--agent", "--", "text after consumed delimiter"},
		{"add", "parseInt prefix", "--limit", "+2.7suffix", "--no-supersede-hint"},
		{"add", "unknown short flag", "-xyz", "--no-supersede-hint"},
		{"add", "repeated recognized flags", "--agent", "first", "--agent=last", "--no-supersede-hint"},
	} {
		p.run(args...)
	}
	for _, verb := range []string{"gui", "persona", "user", "useful", "recall", "search", "supersede", "candidate", "hygiene", "report"} {
		if r := p.native([]string{verb}); r.Exit != 1 || !strings.Contains(r.Err, "Native memo implementation unsupported: "+verb) {
			t.Fatalf("unsupported=%+v", r)
		}
	}
}

func TestProductionCLIAndWorkspaceOverride(t *testing.T) {
	p := setup(t)
	for _, args := range [][]string{{"--help"}, {"use", "native"}, {"add", "production CLI fixture #stable", "--no-supersede-hint"}, {"pin", "set", "rule"}, {"pin", "status"}, {"checkpoint", "milestone"}, {"add"}} {
		node, native := p.oracle(args, true), p.native(args)
		if len(args) == 1 && args[0] == "add" {
			// Frozen frontend prints returned Error once. Existing Node root
			// additionally prints a stack; verify that wrapper behavior explicitly
			// rather than reproducing JS source frames in the native frontend.
			diagnostic := "memo add requires text\n\nRun: aios memo --help\n"
			prefix := diagnostic + "Error: " + diagnostic
			stackPattern := regexp.MustCompile(`^` + regexp.QuoteMeta(prefix) + `(?:    at [^\r\n]+\r?\n)+$`)
			if node.Exit != 1 || node.Out != "" || !stackPattern.MatchString(node.Err) || !strings.Contains(node.Err, "at usageError (") || !strings.Contains(node.Err, "at async main (") {
				t.Fatalf("Node production usage wrapper changed: %+v", node)
			}
			if native.Exit != 1 || native.Out != "" || native.Err != diagnostic || native.ErrorCode != "AIOS_MEMO_USAGE" {
				t.Fatalf("native frontend single-diagnostic contract: %+v", native)
			}
			continue
		}
		// Production process has no error-code field; public Run retains it.
		native.ErrorCode = ""
		if a, b := p.normalized(node, p.node), p.normalized(native, p.goRoot); a != b {
			t.Fatalf("%q Node=%+v Go=%+v", args, a, b)
		}
	}
	for _, arg := range []string{"--workspace", "--workspace="} {
		root := filepath.Join(p.goRoot, "override")
		nodeRoot := filepath.Join(p.node, "override")
		for _, dir := range []string{root, nodeRoot} {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
		}
		args := []string{"add", "workspace override", "--no-supersede-hint", arg}
		nodeArgs := append([]string{}, args...)
		if arg == "--workspace" {
			args = append(args, root)
			nodeArgs = append(nodeArgs, nodeRoot)
		} else {
			args[len(args)-1] += root
			nodeArgs[len(nodeArgs)-1] += nodeRoot
		}
		node, r := p.oracle(nodeArgs, false), p.native(args)
		if a, b := p.normalized(node, p.node), p.normalized(r, p.goRoot); a != b {
			t.Fatalf("workspace extraction Node=%+v Go=%+v", a, b)
		}
		if r.Exit != 0 {
			t.Fatal(r)
		}
		requireEqual(t, snapshot(t, root), snapshot(t, nodeRoot))
	}
}

func TestPublicRunWithoutNodeOnPath(t *testing.T) {
	p := setup(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestMemoChild$")
	cmd.Env = append(os.Environ(), "AIOS_MEMO_TEST_CHILD=1", "AIOS_MEMO_TEST_WORKSPACE="+p.goRoot, `AIOS_MEMO_TEST_ARGS=["add","native without Node","--no-supersede-hint"]`, "PATH="+filepath.Join(p.home, "empty"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child: %v %s", err, out)
	}
	if !eventIDPattern.Match(out) || !strings.HasPrefix(string(out), "Memo added: ") {
		t.Fatalf("stdout %q", out)
	}
}
