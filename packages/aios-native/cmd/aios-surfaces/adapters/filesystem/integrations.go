package filesystem

import (
	"context"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

type IntegrationStore struct{ ConfigurationStore }

func (IntegrationStore) Write(ctx context.Context, file string, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0644)
}
func (store IntegrationStore) WriteLedger(ctx context.Context, file string, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	temporary := filepath.Join(filepath.Dir(file), "."+safeSegment(filepath.Base(file))+"."+uuid.NewString()+".tmp")
	defer os.Remove(temporary)
	if err := store.Write(ctx, temporary, raw); err != nil {
		return err
	}
	return os.Rename(temporary, file)
}
