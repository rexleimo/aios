package icu

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type bundleFile struct{ Name, SHA256 string }
type bundleManifest struct {
	SchemaVersion                                    int
	Platform, ICU, Unicode, Data, CLDR, SymbolSuffix string
	ArchiveSHA256, SourceArchiveSHA256               string
	Files                                            map[string]bundleFile
}
type libraryBundle struct {
	suffix string
	files  map[string]string
}

type loadedLibrary struct {
	api     *bindings
	handles []uintptr
}

func bundlePlatform() string {
	osName, arch := runtime.GOOS, runtime.GOARCH
	if osName == "windows" {
		osName = "win32"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	return osName + "-" + arch
}

// 未显式配置时只找二进制相邻的已准备目录；服务启动不下载，也不猜系统库。
func libraryDirectory(directory string) (string, error) {
	if directory == "" {
		directory = os.Getenv("AIOS_ICU_LIBRARY_DIR")
	}
	if directory == "" {
		executable, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("ICU executable path: %w", err)
		}
		directory = filepath.Join(filepath.Dir(executable), "icu", bundlePlatform())
	}
	if !filepath.IsAbs(directory) {
		return "", fmt.Errorf("ICU library directory must be absolute: %s", directory)
	}
	canonical, err := filepath.EvalSymlinks(directory)
	if err != nil {
		// 依赖缺失不是事件目录缺失；不能让遍历器把此错误当作 os.ErrNotExist 吞掉。
		return "", fmt.Errorf("ICU bundle directory %s (prepare pinned ICU 78.3): %v", directory, err)
	}
	return filepath.Clean(canonical), nil
}

func readBundle(directory string) (*libraryBundle, error) {
	file, err := os.Open(filepath.Join(directory, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("ICU 78.3 bundle manifest: %v", err)
	}
	defer file.Close()
	var manifest bundleManifest
	decoder := json.NewDecoder(io.LimitReader(file, 65537))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("ICU bundle manifest: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("ICU bundle manifest has trailing content")
	}
	if manifest.SchemaVersion != 1 || manifest.Platform != bundlePlatform() || manifest.SymbolSuffix != "_78" ||
		manifest.ICU != "78.3.0.0" || manifest.Unicode != "17.0.0.0" || manifest.Data != "78.3.0.0" || manifest.CLDR != "48.0.0.0" {
		return nil, fmt.Errorf("ICU bundle requires ICU/data 78.3, Unicode 17, CLDR 48 for %s", bundlePlatform())
	}
	bundle := &libraryBundle{suffix: manifest.SymbolSuffix, files: map[string]string{}}
	if len(manifest.Files) != 4 {
		return nil, fmt.Errorf("ICU bundle requires data, common, i18n and license files")
	}
	seen := map[string]bool{}
	for _, role := range []string{"data", "common", "i18n", "license"} {
		entry, ok := manifest.Files[role]
		if !ok || entry.Name == "" || entry.Name == "." || strings.ContainsAny(entry.Name, `/\:`) || seen[entry.Name] {
			return nil, fmt.Errorf("ICU %s has invalid bundle filename", role)
		}
		seen[entry.Name] = true
		expected, err := hex.DecodeString(entry.SHA256)
		if err != nil || len(expected) != sha256.Size {
			return nil, fmt.Errorf("ICU %s requires a SHA-256 pin", role)
		}
		name := filepath.Join(directory, entry.Name)
		info, err := os.Lstat(name)
		if err != nil {
			return nil, fmt.Errorf("ICU %s: %v", role, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("ICU %s must be a regular bundle file", role)
		}
		source, err := os.Open(name)
		if err != nil {
			return nil, fmt.Errorf("ICU %s: %v", role, err)
		}
		hash := sha256.New()
		_, copyErr := io.Copy(hash, source)
		closeErr := source.Close()
		if copyErr != nil {
			return nil, fmt.Errorf("ICU %s checksum: %w", role, copyErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("ICU %s checksum: %w", role, closeErr)
		}
		if hex.EncodeToString(hash.Sum(nil)) != strings.ToLower(entry.SHA256) {
			return nil, fmt.Errorf("ICU %s SHA-256 mismatch", role)
		}
		bundle.files[role] = name
	}
	return bundle, nil
}

// 版本号由已加载库自报；manifest 和真实库必须同时满足固定兼容契约。
func validateICU(read func(string, *byte, *int32) error) error {
	for _, check := range []struct {
		name     string
		expected [4]byte
	}{
		{"u_getVersion", [4]byte{78, 3, 0, 0}},
		{"u_getUnicodeVersion", [4]byte{17, 0, 0, 0}},
		{"u_getDataVersion", [4]byte{78, 3, 0, 0}},
		{"ulocdata_getCLDRVersion", [4]byte{48, 0, 0, 0}},
	} {
		var actual [4]byte
		status := int32(0)
		var pins runtime.Pinner
		pins.Pin(&actual[0])
		pins.Pin(&status)
		err := read(check.name, &actual[0], &status)
		pins.Unpin()
		if err != nil {
			return fmt.Errorf("ICU 78.3 version probe %s: %w", check.name, err)
		}
		if status > 0 || actual != check.expected {
			return fmt.Errorf("ICU 78.3/Unicode17 incompatible %s: version %v, status %d (required %v)", check.name, actual, status, check.expected)
		}
	}
	return nil
}
