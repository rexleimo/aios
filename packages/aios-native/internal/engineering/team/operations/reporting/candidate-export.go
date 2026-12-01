package reporting

import (
	"context"
	"os"
	"path/filepath"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// CandidateExporter writes a manual review artifact. The legacy default display
// path is an original source contract, independent of canonical session control
// state. An explicit output path changes only the template destination.
type CandidateExporter struct {
	Root  string
	Now   func() time.Time
	Write func(string, []byte) error
}

func (e CandidateExporter) Export(ctx context.Context, state, options j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	session := candidateText(state.Get("selection").Get("sessionId"), trim(state.Get("session").Get("sessionId")))
	if session == "" {
		return j.Value{Kind: j.Null}, nil
	}
	root := text16.TrimSpace(e.Root)
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return j.Value{}, err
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
	view := j.Obj()
	for _, key := range options.Keys() {
		view.Set(key, options.Get(key))
	}
	view.Set("rootDir", j.Str(root))
	view.Set("generatedAt", j.Str(stamp))
	content := []byte(text16.UTF8(CandidateTemplate(state, view)) + "\n")
	if err := os.MkdirAll(filepath.Dir(absolute), 0755); err != nil {
		return j.Value{}, err
	}
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	write := e.Write
	if write == nil {
		write = func(file string, data []byte) error { return os.WriteFile(file, data, 0644) }
	}
	if err := write(absolute, content); err != nil {
		return j.Value{}, err
	}
	return j.Obj(j.Field("artifactPath", j.Str(filepath.ToSlash(relative))), j.Field("generatedAt", j.Str(stamp))), nil
}
