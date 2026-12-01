package compression_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/compression"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type captured struct {
	Status int    `json:"status"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}
type headroomObservations map[string]captured

func (e headroomObservations) Capture(ctx context.Context, command string, args []string, d time.Duration) (c.Capture, error) {
	value, ok := e[command+" "+strings.Join(args, " ")]
	if !ok {
		value.Status = 1
	}
	return c.Capture{Status: value.Status, Stdout: value.Stdout, Stderr: value.Stderr, Started: true}, ctx.Err()
}
func (e headroomObservations) Script(context.Context, string, time.Duration) (bool, error) {
	panic("read-only headroom oracle probe attempted installation")
}
func TestHeadroomProbePlanAndSmokeAgainstActualOriginal(t *testing.T) {
	cases := []struct {
		name, python, headroom, manager string
		smokeFailure                    bool
	}{{"missing", "", "", "", false}, {"old-python", "Python 3.9.9", "", "uv", false}, {"uv", "Python 3.10.0", "", "uv", false}, {"pipx", "Python 3.12.0", "", "pipx", false}, {"no-manager", "Python 3.12.0", "", "", false}, {"installed", "Python 3.12.0", "headroom 0.31.5", "uv", false}, {"unsupported", "Python 3.12.0", "headroom 0.32.0", "uv", false}, {"smoke-failure", "Python 3.12.0", "headroom 0.31.5", "uv", true}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			observed := headroomObservations{}
			if tc.python != "" {
				observed["python3 --version"] = captured{Status: 0, Stdout: tc.python}
			}
			if tc.manager != "" {
				observed[tc.manager+" --version"] = captured{Status: 0, Stdout: "1.0.0"}
			}
			if tc.headroom != "" {
				observed["headroom --version"] = captured{Status: 0, Stdout: tc.headroom}
				for _, args := range []string{"--help", "wrap --help", "mcp serve --help"} {
					observed["headroom "+args] = captured{Status: 0}
				}
				observed["where.exe headroom"] = captured{Status: 0, Stdout: filepath.Join(root, "headroom.exe")}
				observed["which headroom"] = observed["where.exe headroom"]
			}
			if tc.smokeFailure {
				observed["headroom --help"] = captured{Status: 1}
			}
			input, err := json.Marshal(map[string]any{"operation": "headroom", "workspace": root, "dryRun": true, "captures": observed})
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(root, "input.json")
			if err = os.WriteFile(file, input, 0600); err != nil {
				t.Fatal(err)
			}
			script, err := filepath.Abs("../../tests/oracle.mjs")
			if err != nil {
				t.Fatal(err)
			}
			node, source := os.Getenv("LIFECYCLE_ORACLE_NODE"), os.Getenv("INIT_ORACLE_ROOT")
			if node == "" || source == "" {
				t.Fatal("frozen original oracle missing")
			}
			var out, stderr bytes.Buffer
			child, err := native.StartOwned(context.Background(), native.Spec{Path: node, Args: []string{script, source, file}, Cwd: root}, nil, &out, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			proof, e := child.Wait()
			ce := child.Close()
			if e != nil || ce != nil || proof.ChildExit != 0 || !proof.ReadersJoined || !proof.InputJoined || !proof.OwnedTreeGone || proof.CleanupError != nil {
				t.Fatal("source oracle lifecycle", proof, e, ce, stderr.String())
			}
			var reply struct {
				Result struct{ Status string }
				Error  any
			}
			if err = json.Unmarshal(out.Bytes(), &reply); err != nil {
				t.Fatal(err, out.String())
			}
			if reply.Error != nil {
				t.Fatal(reply.Error)
			}
			service, err := c.New(c.Config{Home: root, Workspace: root, Platform: "win32", Environment: map[string]string{}, Executor: observed})
			if err != nil {
				t.Fatal(err)
			}
			got, err := service.Ensure(context.Background(), c.Options{DryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			if got.Headroom != reply.Result.Status {
				t.Fatalf("headroom canonical plan/smoke changed: Go=%s Node=%s", got.Headroom, reply.Result.Status)
			}
		})
	}
}
