package shell

import (
	"context"
	"io"
	"os/exec"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func start(ctx context.Context, request Request, stdout, stderr io.Writer) (*exec.Cmd, func(), error) {
	// 中文注释：cmd.exe 不使用 CommandLineToArgvW 规则，不能把引号变成反斜杠转义。
	return process.Start(ctx, process.Spec{
		Path: "cmd.exe", Cwd: request.Cwd,
		WindowsCommandLine: `cmd.exe /d /s /c "` + request.Command + `"`,
	}, stdout, stderr)
}
