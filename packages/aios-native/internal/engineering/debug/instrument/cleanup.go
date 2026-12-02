package instrument

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
)

type Config struct {
	Files   storage.Files
	Cwd     string
	Execute Executor
}

func Cleanup(ctx context.Context, record, id, workspace, dry d.Value, c Config) (d.Value, error) {
	if c.Files == nil {
		c.Files = storage.OSFiles{}
	}
	resolve := func(p string) string {
		if filepath.IsAbs(p) || c.Cwd == "" {
			return p
		}
		return filepath.Join(c.Cwd, p)
	}

	sessionID := id.StringValue()
	marker := "DH:" + sessionID
	paths := []string{}

	if record.Truthy() {
		files := record.Get("files")
		if files.Kind != d.KindArray && !files.Nullish() {
			return d.U, errors.New("instrument record has invalid files field")
		}
		if files.Kind == d.KindArray && len(files.Items) > 0 {
			for _, f := range files.Items {
				p := f.Get("path")
				if p.Kind != d.KindString || p.Text == "" {
					continue
				}
				if c.Files.Exists(resolve(p.Text)) {
					paths = append(paths, p.Text)
				}
			}
		} else if workspace.Kind == d.KindString && workspace.Text != "" {
			paths = Discovery(ctx, sessionID, workspace.Text, c.Cwd, c.Execute)
		}
	} else if workspace.Kind == d.KindString && workspace.Text != "" {
		paths = Discovery(ctx, sessionID, workspace.Text, c.Cwd, c.Execute)
	}

	scanned, modified, removed := 0, 0, 0
	for _, p := range paths {
		scanned++
		fullPath := resolve(p)
		raw, err := c.Files.Read(fullPath)
		if err != nil {
			continue
		}
		lines := strings.Split(string(raw), "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if !strings.Contains(line, marker) {
				kept = append(kept, line)
			}
		}
		count := len(lines) - len(kept)
		if count > 0 {
			removed += count
			modified++
			if !dry.Truthy() {
				_ = c.Files.Write(fullPath, []byte(strings.Join(kept, "\n")))
			}
		}
	}

	return d.O(
		d.F("sessionId", id),
		d.F("filesScanned", d.N(float64(scanned))),
		d.F("filesModified", d.N(float64(modified))),
		d.F("linesRemoved", d.N(float64(removed))),
		d.F("dryRun", d.B(dry.Truthy())),
	), nil
}
