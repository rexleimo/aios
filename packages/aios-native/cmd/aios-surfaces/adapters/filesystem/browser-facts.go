package filesystem

import (
	"os"
	"path/filepath"
	"runtime"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
)

func Exists(file string) bool { _, err := os.Stat(file); return err == nil }
func IsVolatileRoot(candidate, tmp string, env map[string]string) bool {
	prefixes := []string{}
	add := func(file string) {
		if file == "" {
			return
		}
		file, _ = filepath.Abs(file)
		prefixes = append(prefixes, file)
		if real, err := filepath.EvalSymlinks(file); err == nil {
			prefixes = append(prefixes, real)
		}
	}
	if tmp != "" && filepath.Clean(tmp) != filepath.Clean(os.TempDir()) {
		add(tmp)
	} else {
		add(os.TempDir())
		for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
			add(env[key])
		}
		prefixes = append(prefixes, "/tmp", "/private/tmp")
	}
	resolved, _ := filepath.Abs(candidate)
	real, err := filepath.EvalSymlinks(resolved)
	if err != nil {
		real = resolved
	}
	for _, prefix := range prefixes {
		if c.PathUnder(resolved, prefix, runtime.GOOS == "windows") || c.PathUnder(real, prefix, runtime.GOOS == "windows") {
			return true
		}
	}
	return false
}
