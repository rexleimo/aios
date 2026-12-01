//go:build !windows && !linux

package credentials

import (
	"context"
	"os"
	"runtime"
)

func newSystemStore() Store {
	if runtime.GOOS != "darwin" {
		return unavailable{}
	}
	return NewKeychain(CommandRunner{Executable: "/usr/bin/security"})
}

func newPlatformTestStore(string) (Store, keyLister, bool) {
	return nil, nil, false
}

func lockFile(context.Context, *os.File) error { return nil }
func unlockFile(*os.File) error                { return nil }
