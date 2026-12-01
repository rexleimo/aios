package selection

import (
	_ "embed"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// Native CLI aliases have their own canonical reference templates. Gateway disk
// seed and workspace registry are distinct inputs and must never replace them.
//
//go:embed native-model-templates.json
var templateJSON []byte

func DefaultTemplates() (j.Value, error) { return j.Parse(templateJSON) }
