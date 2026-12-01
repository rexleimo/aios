package stat

import (
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"runtime"
)

// SourceMetadata projects Node fs.Stats fields used by derived source tokens.
// Read's opaque cache signatures remain unchanged. In particular, Windows
// changeTime is a FILETIME tick count, not Unix nanoseconds.
type SourceMetadata struct {
	Exists, Directory bool
	Size              int64
	ModifiedMs        float64
	ChangedMs         float64
}

// SnapshotSignature matches the content-free lstat token used by session
// workspace observation. A symlink's own metadata is observed, never its target.
func SnapshotSignature(file string, info os.FileInfo) (string, error) {
	changed, err := changeTime(file, info)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		changed = (changed - 116444736000000000) * 100
	}
	mode := uint32(info.Mode().Perm())
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		mode |= 0120000
	case info.IsDir():
		mode |= 0040000
	default:
		mode |= 0100000
	}
	if info.Mode()&os.ModeSetuid != 0 {
		mode |= 04000
	}
	if info.Mode()&os.ModeSetgid != 0 {
		mode |= 02000
	}
	if info.Mode()&os.ModeSticky != 0 {
		mode |= 01000
	}
	modified := info.ModTime()
	mtime := float64(modified.Unix())*1000 + float64(modified.Nanosecond())/1e6
	ctime := float64(changed/1e9)*1000 + float64(changed%1e9)/1e6
	return fmt.Sprintf("%d:%d:%s:%s", mode, info.Size(), text16.FiniteNumberString(mtime), text16.FiniteNumberString(ctime)), nil
}

func Source(file string) (SourceMetadata, error) {
	info, err := os.Stat(file)
	if os.IsNotExist(err) {
		return SourceMetadata{}, nil
	}
	if err != nil {
		return SourceMetadata{}, err
	}
	changed, err := changeTime(file, info)
	if err != nil {
		return SourceMetadata{}, err
	}
	if runtime.GOOS == "windows" {
		changed = (changed - 116444736000000000) * 100
	}
	// Match Node's seconds-plus-nanoseconds arithmetic, rather than rounding
	// an already-large floating-point nanosecond counter.
	modified := info.ModTime()
	return SourceMetadata{
		Exists: true, Directory: info.IsDir(), Size: info.Size(),
		ModifiedMs: float64(modified.Unix())*1000 + float64(modified.Nanosecond())/1e6,
		ChangedMs:  float64(changed/1e9)*1000 + float64(changed%1e9)/1e6,
	}, nil
}
