package selection

import (
	_ "embed"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// Native CLI aliases have their own canonical reference templates. Gateway disk
// seed and workspace registry are distinct inputs and must never replace them.
//
//go:embed native-model-templates.json
var templateJSON []byte

func DefaultTemplates() (p.Value, error) { return p.Parse(templateJSON) }
