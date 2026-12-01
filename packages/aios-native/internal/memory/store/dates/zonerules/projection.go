package zonerules

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

const mappingSHA256 = "1294d99ff6a426654fbde37818ed74f485bbf14b8f792536b8e8c6f841411e2f"
const epochsSHA256 = "ebbac484a6b62482d208bf16352baf0011cdef3ca12d1b4bcfcf2eac3f1800ec"

//go:embed data/mapping.json
var mappingData []byte

//go:embed data/raw-epochs.json
var epochsData []byte

type rawEpoch struct {
	At  int64 `json:"at"`
	Raw int   `json:"raw"`
}
type ruleProjection struct {
	mapping map[string]string
	epochs  map[string][]rawEpoch
}

// As with the archive, invalid immutable projection bytes are broken builds.
// No file IO, parsing, validation, or Location construction runs at import time.
var projection = lazyProjection(func() map[string]*zip.File { return archive().files }, mappingData, epochsData)

func lazyProjection(files func() map[string]*zip.File, mapping, epochs []byte) func() *ruleProjection {
	return sync.OnceValue(func() *ruleProjection {
		p, err := readProjection(mapping, epochs, files())
		if err != nil {
			panic(err)
		}
		return p
	})
}

func authenticatedJSON(raw []byte, want string, value any) error {
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("pinned ICU projection SHA-256 mismatch")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("projection trailing data")
	}
	return nil
}

func readProjection(mapping, epochs []byte, files map[string]*zip.File) (*ruleProjection, error) {
	p := &ruleProjection{}
	if err := authenticatedJSON(mapping, mappingSHA256, &p.mapping); err != nil {
		return nil, err
	}
	if err := authenticatedJSON(epochs, epochsSHA256, &p.epochs); err != nil {
		return nil, err
	}
	if err := p.validate(files); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *ruleProjection) validate(files map[string]*zip.File) error {
	if len(files) != archiveMembers || len(p.mapping) != archiveMembers {
		return fmt.Errorf("projection membership count")
	}
	redirects, short, count := 0, 0, 0
	for name, target := range p.mapping {
		if files[name] == nil || files[target] == nil {
			return fmt.Errorf("projection unknown member/target %q -> %q", name, target)
		}
		if p.mapping[target] != target {
			return fmt.Errorf("projection indirect/cyclic target %q", target)
		}
		if target != name {
			redirects++
		}
		if len(name) >= 3 && len(name) <= 4 {
			short++
			if len(p.epochs[name]) == 0 {
				return fmt.Errorf("projection missing raw epochs %q", name)
			}
		}
	}
	for name, rows := range p.epochs {
		if files[name] == nil || len(name) < 3 || len(name) > 4 || len(rows) == 0 || rows[0].At != -8640000000001 {
			return fmt.Errorf("invalid short-name epochs %q", name)
		}
		for i, row := range rows {
			if row.Raw < -86400 || row.Raw > 86400 || i > 0 && (row.At <= rows[i-1].At || row.Raw == rows[i-1].Raw) {
				return fmt.Errorf("invalid nominal raw epoch %q", name)
			}
		}
		count += len(rows)
	}
	if redirects != 257 || short != 19 || len(p.epochs) != 19 || count != 64 {
		return fmt.Errorf("projection pinned cardinality")
	}
	return nil
}

// nominalRaw uses the host clock, never the historical wall date being parsed.
func nominalRaw(name string, hostClock time.Time) (int, bool) {
	if _, ok := archive().files[name]; !ok || len(name) < 3 || len(name) > 4 {
		return 0, false
	}
	rows := projection().epochs[name]
	raw := rows[0].Raw
	for _, row := range rows {
		if hostClock.Unix() < row.At {
			break
		}
		raw = row.Raw
	}
	return raw, true
}
