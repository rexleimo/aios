package projections

import (
	"bytes"
	"context"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
)

type writeSnapshotKey struct{}

// OriginalWriteSnapshot carries the immutable write precondition through the
// existing Files.Write/Remove I/O seam. Concrete writers must still verify it.
func OriginalWriteSnapshot(ctx context.Context) (c.Snapshot, bool) {
	snapshot, ok := ctx.Value(writeSnapshotKey{}).(c.Snapshot)
	snapshot.Raw = append([]byte(nil), snapshot.Raw...)
	return snapshot, ok
}

func sameSnapshot(left, right c.Snapshot) bool {
	return left.Exists == right.Exists && bytes.Equal(left.Raw, right.Raw)
}

func writeProjection(ctx context.Context, files Files, original c.Snapshot, next []byte, remove bool) error {
	original.Raw = append([]byte(nil), original.Raw...)
	ctx = context.WithValue(ctx, writeSnapshotKey{}, original)
	if remove {
		return files.Remove(ctx, original.Path)
	}
	return files.Write(ctx, original.Path, next)
}
