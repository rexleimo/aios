package rex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// CommandConfig identifies the external product and streams its existing public
// command output. It does not inherit the JSON API's finite response limit.
type CommandConfig struct {
	Executable string
	Entry      string
	Root       string
	Output     io.Writer
	Error      io.Writer
}

type commandExit struct{ code int }

func (e *commandExit) Error() string { return "" }
func (e *commandExit) ExitCode() int { return e.code }

// 中文注释：这是固定的跨语言调用桥；只调用独立 Rex 的公开 API，不载入 AIOS JS 或复制判定。
const standardsBootstrap = `import {pathToFileURL} from 'node:url';
const {runStandardsArgs}=await import(pathToFileURL(process.argv[1]).href);
const result=await runStandardsArgs(process.argv.slice(2),{cwd:process.cwd()});
process.exitCode=result.exitCode??0;`

func RunStandards(ctx context.Context, args []string, config CommandConfig) error {
	if config.Executable == "" || config.Entry == "" || config.Root == "" {
		return errors.New("external Rex runtime, public entry and workspace are required")
	}
	entry, err := filepath.Abs(config.Entry)
	if err != nil {
		return fmt.Errorf("resolve external Rex public entry: %w", err)
	}
	argv := append([]string{"--input-type=module", "--eval", standardsBootstrap, "--", entry, "check"}, args...)
	cmd, cleanup, err := process.Start(ctx, process.Spec{Path: config.Executable, Args: argv, Cwd: config.Root}, config.Output, config.Error)
	if err != nil {
		return err
	}
	defer cleanup()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() >= 0 {
			return &commandExit{code: exit.ExitCode()}
		}
		return fmt.Errorf("wait for external Rex standards: %w", err)
	}
	return nil
}
