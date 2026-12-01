// Package assets embeds source-bound declarative data, never executable policy.
package assets

import _ "embed"

//go:embed projections/configuration.json
var Configuration []byte

//go:embed projections/codemap.json
var Codemap []byte
