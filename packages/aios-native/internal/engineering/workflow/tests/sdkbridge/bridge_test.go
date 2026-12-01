// Package sdkbridge builds a test-only adapter of the actual public SDK CLI.
package sdkbridge

import (
	"context"
	"fmt"
	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "cli" && os.Args[2] == "workflow-sdk" {
		config := cli.Config{WorkspaceRoot: os.Getenv("AIOS_PROJECT_ROOT"), InstallationRoot: os.Getenv("AIOS_ROOT_DIR"), Input: os.Stdin, Output: os.Stdout, Error: os.Stderr, HostFactory: newHost}
		if err := cli.RunSDK(context.Background(), config); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
