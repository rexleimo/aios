package instrument

import (
	"context"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Files   storage.Files
	Cwd     string
	Execute Executor
}

func Cleanup(ctx context.Context, record, id, workspace, dry d.Value, c Config) (d.Value, error) {
	return d.Catch(func() d.Value {
		if c.Files == nil {
			c.Files = storage.OSFiles{}
		}
		paths := []string{}
		resolve := func(p string) string {
			p = text16.UTF8(p)
			if filepath.IsAbs(p) {
				return p
			}
			return c.Cwd + string(os.PathSeparator) + p
		}
		files := d.U
		if record.Truthy() {
			files = d.Property(record, "files")
			_ = d.Property(files, "length")
		}
		if record.Truthy() && files.Get("length").JSNumber() > 0 {
			if files.Kind != j.Array {
				panicError("record.files.map is not a function")
			}
			for _, f := range files.Items {
				p := d.Property(f, "path")
				if p.Kind != j.String {
					continue
				}
				if c.Files.Exists(resolve(p.Text)) {
					paths = append(paths, p.Text)
				}
			}
		} else if workspace.Truthy() {
			value, e := d.Catch(func() d.Value { d.Must(workspace.CheckCoercion()); return d.S(workspace.JSString()) })
			if e == nil {
				paths = Discovery(ctx, id.JSString(), value.Text, c.Cwd, c.Execute)
			}
		}
		scanned, modified, removed := 0, 0, 0
		for _, p := range paths {
			scanned++
			_, _ = d.Catch(func() d.Value {
				b, e := c.Files.Read(resolve(p))
				d.Must(e)
				lines := strings.Split(text16.DecodeUTF8(b), "\n")
				kept := []string{}
				for _, line := range lines {
					if !strings.Contains(line, "DH:"+id.JSString()) {
						kept = append(kept, line)
					}
				}
				count := len(lines) - len(kept)
				if count > 0 {
					removed += count
					modified++
					if !dry.Truthy() {
						d.Must(c.Files.Write(resolve(p), []byte(strings.Join(kept, "\n"))))
					}
				}
				return d.U
			})
		}
		return d.O(d.F("sessionId", id), d.F("filesScanned", d.N(float64(scanned))), d.F("filesModified", d.N(float64(modified))), d.F("linesRemoved", d.N(float64(removed))), d.F("dryRun", dry))
	})
}
func panicError(s string) { d.Must(&cleanupError{s}) }

type cleanupError struct{ s string }

func (e *cleanupError) Error() string { return e.s }
