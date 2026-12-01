// Package rexprojection adapts lifecycle requests to the independent Rex public
// product. Rex retains projection rendering, ownership, backup and compensation.
package rexprojection

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Runtime pins come from authenticated installation composition, never request
// parameters. ManifestSHA256 authenticates every row, not a self-reported digest.
type Runtime struct {
	Executable       string `json:"executable"`
	ExecutableSHA256 string `json:"executableSHA256"`
	PackageRoot      string `json:"packageRoot"`
	Manifest         string `json:"manifest"`
	ManifestSHA256   string `json:"manifestSHA256"`
}
type packageFile struct {
	Relative, SHA256 string
	Bytes            int64
}

func checkedFile(ctx context.Context, file, want string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(file) || len(want) != 64 {
		return nil, fmt.Errorf("Rex runtime requires an absolute path and authenticated SHA-256")
	}
	// EvalSymlinks deliberately does not follow junctions on modern Go. Readlink
	// fences all path components, so an ancestor junction cannot escape a pin.
	for current := file; ; current = filepath.Dir(current) {
		if _, err := os.Readlink(current); err == nil {
			return nil, fmt.Errorf("Rex runtime path contains a link")
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	info, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Rex runtime dependency is not a regular file")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != want {
		return nil, fmt.Errorf("Rex runtime dependency digest mismatch: %s", file)
	}
	return raw, nil
}
func (r Runtime) authenticate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, key := range []string{"NODE_OPTIONS", "NODE_PATH"} {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return fmt.Errorf("Rex authenticated runtime rejects inherited %s", key)
		}
	}
	if _, err := checkedFile(ctx, r.Executable, r.ExecutableSHA256); err != nil {
		return err
	}
	raw, err := checkedFile(ctx, r.Manifest, r.ManifestSHA256)
	if err != nil {
		return err
	}
	var manifest struct {
		Package string
		Rows    []packageFile
	}
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	if manifest.Package != "@rexleimo/rex-harness" || len(manifest.Rows) == 0 || !filepath.IsAbs(r.PackageRoot) {
		return fmt.Errorf("invalid independent Rex package manifest")
	}
	expected := map[string]bool{}
	for _, row := range manifest.Rows {
		relative := row.Relative
		if relative == "" || strings.ContainsAny(relative, "\\:\x00") || filepath.IsAbs(relative) || filepath.ToSlash(filepath.Clean(relative)) != relative || relative == ".." || strings.HasPrefix(relative, "../") || expected[relative] {
			return fmt.Errorf("invalid independent Rex package path")
		}
		bytes, err := checkedFile(ctx, filepath.Join(r.PackageRoot, filepath.FromSlash(relative)), row.SHA256)
		if err != nil {
			return err
		}
		if int64(len(bytes)) != row.Bytes {
			return fmt.Errorf("Rex package byte count mismatch")
		}
		expected[relative] = true
	}
	for _, file := range []string{"package.json", "src/index.mjs", "bin/rex-harness.mjs"} {
		if !expected[file] {
			return fmt.Errorf("independent Rex package missing public entry: %s", file)
		}
	}
	found := 0
	err = filepath.WalkDir(r.PackageRoot, func(file string, item os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, e := os.Readlink(file); e == nil {
			return fmt.Errorf("independent Rex package contains a link")
		}
		if item.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(r.PackageRoot, file)
		if e != nil {
			return e
		}
		if !expected[filepath.ToSlash(rel)] {
			return fmt.Errorf("unmanifested independent Rex package file: %s", rel)
		}
		found++
		return nil
	})
	if err != nil {
		return err
	}
	if found != len(expected) {
		return fmt.Errorf("incomplete independent Rex runtime closure")
	}
	return nil
}
