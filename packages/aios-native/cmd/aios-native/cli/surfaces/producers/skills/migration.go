package skills

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	directorylink "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills/directory-link"

	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

func samePath(left, right string) bool {
	a, e := filepath.Abs(left)
	b, f := filepath.Abs(right)
	return e == nil && f == nil && strings.EqualFold(a, b)
}
func linkTo(target string, sources ...string) bool {
	link, err := os.Readlink(target)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join(filepath.Dir(target), link)
	}
	for _, source := range sources {
		if samePath(link, source) {
			return true
		}
	}
	return false
}
func (s Service) archiveRenamed(ctx context.Context, c catalog, e entry, client, root string, o l.Options) error {
	current := filepath.Join(root, e.name)
	owned, err := managed(current, e.metadata(client, o, time.Now()))
	if err != nil {
		return nil
	}
	source, _, err := e.linkSources(c, s.Root, client)
	if err != nil {
		return err
	}
	if !owned && !directorylink.Matches(current, source) {
		return nil
	}
	for oldName, canonical := range aliases {
		if canonical != e.name {
			continue
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		legacy := filepath.Join(root, oldName)
		info, err := os.Lstat(legacy)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		old := entry{name: oldName, relative: oldName}
		owned := false
		if directorylink.IsLink(legacy) {
			owned = linkTo(legacy, filepath.Join(s.Root, "skill-sources", oldName), filepath.Join(s.Root, c.roots[client], oldName))
		} else if info.IsDir() {
			owned, _ = managed(legacy, old.metadata(client, o, time.Now()))
		}
		if !owned {
			s.log("[skip] %s renamed skill is unmanaged; preserved: %s", client, oldName)
			continue
		}
		archive := filepath.Join(filepath.Dir(root), ".aios-retired-skills")
		if err = os.MkdirAll(archive, 0755); err != nil {
			return err
		}
		nonce := make([]byte, 16)
		if _, err = rand.Read(nonce); err != nil {
			return err
		}
		nonce[6] = nonce[6]&0x0f | 0x40
		nonce[8] = nonce[8]&0x3f | 0x80
		destination := filepath.Join(archive, fmt.Sprintf("%s-%x-%x-%x-%x-%x", oldName, nonce[:4], nonce[4:6], nonce[6:8], nonce[8:10], nonce[10:]))
		if err = os.Rename(legacy, destination); err != nil {
			return err
		}
		s.log("[archive] %s renamed skill %s -> %s; backup: %s", client, oldName, e.name, destination)
	}
	return nil
}
