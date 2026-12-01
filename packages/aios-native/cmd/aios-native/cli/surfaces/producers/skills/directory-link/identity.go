package directorylink

import "os"

// Readlink recognizes Windows junctions even when Go >=1.23 reports their mode
// as ModeIrregular. EvalSymlinks does not resolve those junctions on that Go API.
func IsLink(target string) bool { _, err := os.Readlink(target); return err == nil }
func Matches(target, source string) bool {
	if !IsLink(target) {
		return false
	}
	current, err := os.Stat(target)
	if err != nil {
		return false
	}
	wanted, err := os.Stat(source)
	return err == nil && os.SameFile(current, wanted)
}
