package main

import (
	"context"

	"golang.org/x/sys/windows"
)

// Redirected CLI/MCP streams do not need Windows' automatically allocated console
// host. Keep an attached terminal whenever any standard handle uses that console.
func prepareConsoleIO() {
	for _, name := range []uint32{windows.STD_INPUT_HANDLE, windows.STD_OUTPUT_HANDLE, windows.STD_ERROR_HANDLE} {
		handle, err := windows.GetStdHandle(name)
		if err != nil || handle == 0 || handle == windows.InvalidHandle {
			return
		}
		var mode uint32
		if windows.GetConsoleMode(handle, &mode) == nil {
			return
		}
	}
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()
}

func runStandaloneCommand(ctx context.Context, selected command, args []string) error {
	return selected.run(ctx, args)
}
