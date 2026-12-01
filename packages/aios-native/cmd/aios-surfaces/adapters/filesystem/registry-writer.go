package filesystem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type RegistryWriteResult struct {
	Acquired, Released, CallbackCompleted, Nested bool
	LockPath, Revision                            string
}

func registryRevision(root, file string) (string, error) {
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		raw, err = os.ReadFile(filepath.Join(root, "scripts", "lib", "tooling", "specs", "registry", "model-registry.json"))
	}
	if err != nil {
		return "", err
	}
	value, err := v.Parse(raw)
	if err != nil {
		return "", err
	}
	if value.Kind != v.Object {
		return "", errors.New("registry must be a JSON object")
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
func WithRegistryWriter(ctx context.Context, root, file string, expected *string, operation func(context.Context) error) (result RegistryWriteResult, err error) {
	if err = c.CheckWriterContext(ctx); err != nil {
		return
	}
	if operation == nil {
		return result, c.Failure("INVALID_REQUEST", "registry callback is required", 400)
	}
	if filepath.Clean(file) != filepath.Join(filepath.Clean(root), "memory", "specs", "model-registry.json") {
		return result, c.Failure("INVALID_REQUEST", "registryPath must be the canonical rootDir/memory/specs/model-registry.json", 400)
	}
	if parent := c.RegistrySessionFrom(ctx); parent != nil {
		if filepath.Clean(parent.File) != filepath.Clean(file) {
			return result, c.Failure("INVALID_REQUEST", "nested writer requires the same canonical registry", 400)
		}
		result = RegistryWriteResult{Acquired: true, Nested: true, LockPath: parent.LockPath}
		result.Revision, err = registryRevision(root, file)
		if err != nil {
			return
		}
		if expected != nil && *expected != result.Revision {
			return result, c.Failure("REGISTRY_STALE", "the registry changed since it was read; reload before saving", 409)
		}
		err = operation(ctx)
		result.CallbackCompleted = err == nil
		return
	}
	parent := filepath.Dir(file)
	if err = os.MkdirAll(parent, 0755); err != nil {
		return
	}
	parent, err = filepath.EvalSymlinks(parent)
	if err != nil {
		return
	}
	result.LockPath = filepath.Join(parent, filepath.Base(file)+".write-lock")
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		err = os.Mkdir(result.LockPath, 0755)
		if err == nil {
			result.Acquired = true
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return
		}
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return result, ctx.Err()
		case <-deadline.C:
			timer.Stop()
			return result, c.Failure("REGISTRY_LOCKED", "model registry is locked; retry later (an abandoned .write-lock requires manual recovery)", 423)
		case <-timer.C:
		}
	}
	session := &c.RegistrySession{File: file, LockPath: result.LockPath}
	session.Active.Store(true)
	defer func() {
		session.Active.Store(false)
		releaseErr := syscall.Rmdir(result.LockPath)
		result.Released = releaseErr == nil
		err = errors.Join(err, releaseErr)
	}()
	if err = c.CheckWriterContext(ctx); err != nil {
		return
	}
	result.Revision, err = registryRevision(root, file)
	if err != nil {
		return
	}
	if expected != nil && *expected != result.Revision {
		return result, c.Failure("REGISTRY_STALE", "the registry changed since it was read; reload before saving", 409)
	}
	callbackCtx := c.WithRegistrySession(ctx, session)
	err = operation(callbackCtx)
	result.CallbackCompleted = err == nil
	if err == nil {
		err = c.CheckWriterContext(callbackCtx)
	}
	return
}
