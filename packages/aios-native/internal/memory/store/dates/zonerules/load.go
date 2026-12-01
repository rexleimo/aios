// Package zonerules owns the Node Date reference's complete pinned IANA dataset.
package zonerules

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"sync"
	"time"
)

const archiveSHA256 = "b8abc3aab3eb46ab8d7cc7c555ed8dd9adb75e1bc1fa36ee23f990889109bb13"
const archiveMembers = 598

//go:generate go run ./generate
//go:embed data/zoneinfo.zip
var archiveData []byte

type catalog struct {
	files     map[string]*zip.File
	mu        sync.Mutex
	locations map[string]*time.Location
}

// Do not authenticate/index until a named-zone calculation needs data.
// Immutable embedded-asset errors are broken builds, never SDK fallback signals.
var archive = sync.OnceValue(func() *catalog {
	files, err := openArchive(archiveData)
	if err != nil {
		panic(err)
	}
	return &catalog{files: files, locations: make(map[string]*time.Location)}
})

func openArchive(raw []byte) (map[string]*zip.File, error) {
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != archiveSHA256 {
		return nil, fmt.Errorf("pinned IANA 2026b archive SHA-256 mismatch")
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("pinned IANA 2026b archive: %w", err)
	}
	if len(reader.File) != archiveMembers {
		return nil, fmt.Errorf("pinned IANA 2026b requires %d TZif members", archiveMembers)
	}
	files := make(map[string]*zip.File, archiveMembers)
	for _, file := range reader.File {
		if !file.Mode().IsRegular() || file.Method != zip.Store || files[file.Name] != nil {
			return nil, fmt.Errorf("pinned IANA 2026b invalid member %q", file.Name)
		}
		files[file.Name] = file
	}
	return files, nil
}

// Load resolves an exact archive name. Nonmembers retain the caller's existing
// alias/custom-offset/system fallback policy. No environment or disk is changed.
func Load(name string) (*time.Location, bool) {
	return archive().load(name, projection)
}

func (c *catalog) load(name string, rules func() *ruleProjection) (*time.Location, bool) {
	_, ok := c.files[name]
	if !ok {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if loc := c.locations[name]; loc != nil {
		return loc, true
	}
	member := rules().mapping[name]
	file := c.files[member]
	reader, err := file.Open()
	if err != nil {
		panic(fmt.Errorf("pinned IANA 2026b member %q: %w", name, err))
	}
	raw, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil {
		panic(fmt.Errorf("pinned IANA 2026b member %q: read=%v close=%v", name, err, closeErr))
	}
	loc, err := time.LoadLocationFromTZData(name, raw)
	if err != nil {
		panic(fmt.Errorf("pinned IANA 2026b TZif %q: %w", name, err))
	}
	c.locations[name] = loc
	return loc, true
}
