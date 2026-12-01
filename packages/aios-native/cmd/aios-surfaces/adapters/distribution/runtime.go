package distribution

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

// NativeRuntime is the native artifact-selection boundary. It never consults
// PATH, inherited AIOS_ROOT or a Node backend when authentication fails.
type NativeRuntime struct{ Platform, Arch string }
type declaration struct {
	Manifest       string `json:"manifest"`
	ManifestSHA256 string `json:"manifestSha256"`
}
type capabilities struct {
	SchemaVersion           int `json:"schemaVersion"`
	Runtime, Platform, Arch string
	BinarySHA256            string `json:"binarySha256"`
	Commands, Services      []string
	NativeDependencies      map[string]declaration `json:"nativeDependencies"`
}

func child(root, relative string) (string, error) {
	if relative == "" || strings.ContainsAny(relative, ":\x00") || filepath.IsAbs(relative) {
		return "", fmt.Errorf("invalid artifact relative path")
	}
	target := filepath.Join(root, relative)
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("artifact path escapes root")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	rel, err = filepath.Rel(realRoot, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("artifact resolves outside root")
	}
	return target, nil
}
func hashFile(root, relative, expected string) (string, error) {
	file, err := child(root, relative)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("artifact is not regular file")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	actual := hex.EncodeToString(hash[:])
	if len(expected) != 64 || actual != expected {
		return "", fmt.Errorf("artifact hash mismatch: %s", relative)
	}
	return file, nil
}
func contains(values []string, needle string) bool {
	for _, item := range values {
		if item == needle {
			return true
		}
	}
	return false
}
func (n NativeRuntime) Authenticate(ctx context.Context, install string) (d.Runtime, error) {
	if err := ctx.Err(); err != nil {
		return d.Runtime{}, err
	}
	install, err := filepath.Abs(install)
	if err != nil {
		return d.Runtime{}, err
	}
	platform, arch := n.Platform, n.Arch
	if platform == "" {
		platform = runtime.GOOS
	}
	if platform == "windows" {
		platform = "win32"
	}
	if arch == "" {
		arch = runtime.GOARCH
	}
	if arch == "amd64" {
		arch = "x64"
	}
	native := filepath.Join(install, "dist", "native")
	target := filepath.Join(native, platform+"-"+arch)
	info, err := os.Stat(target)
	if err == nil && !info.IsDir() {
		return d.Runtime{}, fmt.Errorf("native target is not directory")
	}
	targeted := err == nil && info.IsDir()
	if !targeted {
		if err != nil && !os.IsNotExist(err) {
			return d.Runtime{}, err
		}
		target = native
	}
	manifestPath, err := child(install, filepath.ToSlash(mustRelative(install, filepath.Join(target, "capabilities.json"))))
	if err != nil {
		return d.Runtime{}, err
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return d.Runtime{}, err
	}
	var manifest capabilities
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return d.Runtime{}, err
	}
	if manifest.SchemaVersion != 1 || manifest.Runtime != "aios-native" || !contains(manifest.Commands, "cli") || !contains(manifest.Services, "shell") {
		return d.Runtime{}, fmt.Errorf("native CLI capability unavailable")
	}
	if targeted && (manifest.Platform != platform || manifest.Arch != arch) {
		return d.Runtime{}, fmt.Errorf("native target mismatch")
	}
	distRaw, distErr := os.ReadFile(filepath.Join(native, "distribution.json"))
	if distErr == nil {
		var dist struct {
			SchemaVersion   int `json:"schemaVersion"`
			Runtime         string
			Targets         map[string]struct{ Platform, Arch, CapabilitiesSHA256 string }
			RequiredTargets []string
		}
		if err = json.Unmarshal(distRaw, &dist); err != nil {
			return d.Runtime{}, err
		}
		if dist.SchemaVersion != 1 || dist.Runtime != "aios-native" || len(dist.RequiredTargets) == 0 {
			return d.Runtime{}, fmt.Errorf("invalid native distribution")
		}
		for _, key := range dist.RequiredTargets {
			if _, ok := dist.Targets[key]; !ok {
				return d.Runtime{}, fmt.Errorf("missing required target")
			}
		}
		row, ok := dist.Targets[platform+"-"+arch]
		hash := sha256.Sum256(raw)
		if !ok || !targeted || row.Platform != platform || row.Arch != arch || row.CapabilitiesSHA256 != hex.EncodeToString(hash[:]) {
			return d.Runtime{}, fmt.Errorf("distribution capability hash mismatch")
		}
	} else if !os.IsNotExist(distErr) {
		return d.Runtime{}, distErr
	}
	binaryName := "aios-native"
	if platform == "win32" {
		binaryName += ".exe"
	}
	binary, err := hashFile(target, binaryName, manifest.BinarySHA256)
	if err != nil {
		return d.Runtime{}, err
	}
	if platform != "win32" {
		info, err := os.Stat(binary)
		if err != nil || info.Mode().Perm()&0111 == 0 {
			return d.Runtime{}, fmt.Errorf("native binary is not executable")
		}
	}
	for _, dependency := range manifest.NativeDependencies {
		file, err := hashFile(target, dependency.Manifest, dependency.ManifestSHA256)
		if err != nil {
			return d.Runtime{}, err
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return d.Runtime{}, err
		}
		var libraries struct {
			Files map[string]struct{ Name, SHA256 string }
		}
		if err = json.Unmarshal(raw, &libraries); err != nil {
			return d.Runtime{}, err
		}
		if len(libraries.Files) == 0 {
			return d.Runtime{}, fmt.Errorf("native dependency files missing")
		}
		for _, library := range libraries.Files {
			if strings.ContainsAny(library.Name, "/\\:") {
				return d.Runtime{}, fmt.Errorf("invalid native library name")
			}
			if _, err = hashFile(filepath.Dir(file), library.Name, library.SHA256); err != nil {
				return d.Runtime{}, err
			}
		}
	}
	return d.Runtime{Executable: binary, SHA256: manifest.BinarySHA256, Root: install}, nil
}
func mustRelative(root, file string) string { rel, _ := filepath.Rel(root, file); return rel }
