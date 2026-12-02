package reporting

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// CandidateExporter writes a manual review artifact. The legacy default display
// path is an original source contract, independent of canonical session control
// state. An explicit output path changes only the template destination.
type CandidateExporter struct {
	Root  string
	Now   func() time.Time
	Write func(string, []byte) error
}

func (e CandidateExporter) Export(ctx context.Context, state, options p.Value) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	session := candidateText(state.Get("selection").Get("sessionId"), trim(state.Get("session").Get("sessionId")))
	if session == "" {
		return p.Null(), nil
	}
	root := strings.TrimSpace(e.Root)
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return p.Value{}, err
		}
	}
	now := time.Now
	if e.Now != nil {
		now = e.Now
	}
	at := now().UTC()
	stamp := at.Format("2006-01-02T15:04:05.000Z")
	requested := trim(options.Get("outputPath"))
	relative := requested
	if relative == "" {
		relative = filepath.Join("memory", "context-db", "sessions", session, "artifacts", "skill-candidate-patch-template-"+at.Format("20060102T150405Z")+".md")
	} else {
		relative = filepath.Clean(relative)
	}
	absolute := relative
	if !filepath.IsAbs(absolute) {
		absolute = filepath.Join(root, absolute)
	}
	view := p.Obj()
	for _, key := range options.Keys() {
		view.Set(key, options.Get(key))
	}
	view.Set("rootDir", p.Str(root))
	view.Set("generatedAt", p.Str(stamp))
	content := []byte(CandidateTemplate(state, view) + "\n")
	if err := os.MkdirAll(filepath.Dir(absolute), 0755); err != nil {
		return p.Value{}, err
	}
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	write := e.Write
	if write == nil {
		write = func(file string, data []byte) error { return os.WriteFile(file, data, 0644) }
	}
	if err := write(absolute, content); err != nil {
		return p.Value{}, err
	}
	return p.Obj(p.Field("artifactPath", p.Str(filepath.ToSlash(relative))), p.Field("generatedAt", p.Str(stamp))), nil
}
