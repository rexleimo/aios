package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Source struct {
	Digest string   `json:"digest"`
	Files  []string `json:"files"`
	Bytes  int      `json:"bytes"`
}
type Manifest struct {
	SchemaVersion int    `json:"schemaVersion"`
	Storage       string `json:"storage"`
	BuiltAt       string `json:"builtAt"`
	Source        Source `json:"source"`
	Records       int    `json:"records"`
	Docs          string `json:"docs"`
}
type derivedDoc struct {
	ID       any `json:"id"`
	EventID  any `json:"eventId"`
	Storage  any `json:"storage"`
	Space    any `json:"space"`
	SpaceKey any `json:"spaceKey"`
	TS       any `json:"ts"`
	Text     any `json:"text"`
	Refs     any `json:"refs"`
}

func sourceDigest(ctx context.Context, s *store.Store, storage string) (Source, error) {
	out := Source{Files: []string{}}
	files, err := s.CanonicalFiles(ctx, storage)
	if err != nil {
		return out, err
	}
	h := sha256.New()
	for _, file := range files {
		if err = ctx.Err(); err != nil {
			return out, err
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return out, err
		}
		relative, err := filepath.Rel(s.MemoRoot, file)
		if err != nil {
			return out, err
		}
		relative = filepath.ToSlash(relative)
		h.Write([]byte(relative))
		h.Write([]byte{0})
		h.Write(raw)
		h.Write([]byte{0})
		out.Files = append(out.Files, relative)
		out.Bytes += len(raw)
	}
	out.Digest = hex.EncodeToString(h.Sum(nil))
	return out, nil
}

// These narrowly scoped physical operations default to real I/O. Same-package
// protocol tests restore each substitution before their next sequential case.
var writeDerivedDocs = writeText

func Rebuild(ctx context.Context, s *store.Store, storage string) (Manifest, error) {
	resolved, err := selected(s, storage)
	if err != nil {
		return Manifest{}, err
	}
	events, err := s.Collect(ctx, resolved, "")
	if err != nil {
		return Manifest{}, err
	}
	source, err := sourceDigest(ctx, s, resolved)
	if err != nil {
		return Manifest{}, err
	}
	if err = sortEvents(s, events); err != nil {
		return Manifest{}, err
	}
	var docs strings.Builder
	for _, e := range events {
		line, err := text16.Marshal(derivedDoc{e["eventId"], e["eventId"], e["storage"], e["space"], e["spaceKey"], e["ts"], e["text"], e["refs"]})
		if err != nil {
			return Manifest{}, err
		}
		docs.Write(line)
		docs.WriteByte('\n')
	}
	manifest := Manifest{1, resolved, nowISO(), source, len(events), "docs.jsonl"}
	dir := filepath.Join(s.MemoRoot, "derived", resolved)
	if err = ctx.Err(); err != nil {
		return Manifest{}, err
	}
	if err = os.RemoveAll(dir); err != nil {
		return Manifest{}, err
	}
	if err = writeDerivedDocs(filepath.Join(dir, "docs.jsonl"), docs.String()); err != nil {
		return Manifest{}, err
	}
	raw, err := text16.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	err = atomicText(filepath.Join(dir, "manifest.json"), string(raw)+"\n")
	return manifest, err
}
