package compression_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/compression"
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
	panic("read-only headroom dry-run probe attempted installation")
}

func TestHeadroomProbePlanAndSmokeContracts(t *testing.T) {
	cases := []struct {
		name, python, headroom, manager string
		smokeFailure                    bool
		wantStatus                      string
	}{
		{"missing", "", "", "", false, "unsupported-platform"},
		{"old-python", "Python 3.9.9", "", "uv", false, "unsupported-platform"},
		{"uv", "Python 3.10.0", "", "uv", false, "missing"},
		{"pipx", "Python 3.12.0", "", "pipx", false, "missing"},
		{"no-manager", "Python 3.12.0", "", "", false, "unsupported-platform"},
		{"installed", "Python 3.12.0", "headroom 0.31.5", "uv", false, "installed"},
		{"unsupported", "Python 3.12.0", "headroom 0.32.0", "uv", false, "unsupported-version"},
		{"smoke-failure", "Python 3.12.0", "headroom 0.31.5", "uv", true, "failed"},
	}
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
			service, err := c.New(c.Config{Home: root, Workspace: root, Platform: "win32", Environment: map[string]string{}, Executor: observed})
			if err != nil {
				t.Fatal(err)
			}
			got, err := service.Ensure(context.Background(), c.Options{DryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			if got.Headroom != tc.wantStatus {
				t.Fatalf("headroom canonical plan/smoke changed: got=%s want=%s", got.Headroom, tc.wantStatus)
			}
		})
	}
}
