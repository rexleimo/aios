// Package entropy adapts Team's entropy request to the canonical Lifecycle producer.
package entropy

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/lifecycle/govern/entropy"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
)

type Request struct {
	Root, Session, Mode string
	Retain, MinAgeHours int
	PersistEvidence     bool
}
type Adapter struct {
	Context *executioncontext.Context
	Now     func() time.Time
}

func (a Adapter) Execute(ctx context.Context, request Request) (json.RawMessage, error) {
	options, err := domain.Normalize(domain.Options{SessionID: request.Session, Mode: request.Mode, Retain: request.Retain, MinAgeHours: request.MinAgeHours, PersistEvidence: request.PersistEvidence})
	if err != nil {
		return nil, err
	}
	config := domain.Config{Workspace: request.Root, Now: a.Now}
	if options.Mode != "off" {
		if a.Context == nil {
			return nil, fmt.Errorf("entropy canonical ContextDB context unavailable")
		}
		root, err := filepath.Abs(request.Root)
		if err != nil {
			return nil, err
		}
		workspace, err := filepath.Abs(a.Context.Workspace)
		if err != nil {
			return nil, err
		}
		if root != workspace {
			return nil, fmt.Errorf("entropy workspace differs from canonical ContextDB owner")
		}
		if err := a.Context.Open(); err != nil {
			return nil, err
		}
		config.ContextDBRoot = a.Context.Data.Root
		config.Evidence = canonicalEvidence{data: a.Context.Data}
		engine, err := icu.New()
		if err != nil {
			return nil, err
		}
		defer engine.Close()
		config.Compare = engine.Compare
	}
	report, err := domain.Execute(ctx, config, options)
	if err != nil {
		return nil, err
	}
	return p.MarshalJSONValue(report)
}
