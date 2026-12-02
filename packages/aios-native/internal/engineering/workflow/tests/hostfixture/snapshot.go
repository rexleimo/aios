package hostfixture

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// ProjectionSnapshot reads only AIOS-owned accepted views, never Rex state files.
func ProjectionSnapshot(t *testing.T, root string) p.Value {
	t.Helper()
	snapshot := p.Obj()
	for _, relative := range []string{".aios/planning/active.json", ".aios/planning/plans", ".aios/evidence", ".rex-harness/artifacts"} {
		target := filepath.Join(root, relative)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(target, func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			name, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			snapshot.Set(filepath.ToSlash(name), p.Str(p.Hash(raw)))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return snapshot
}
