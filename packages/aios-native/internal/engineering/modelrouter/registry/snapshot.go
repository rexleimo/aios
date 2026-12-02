package registry

import p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"

type Snapshot struct {
	Document p.Value
	File     string
	Text     []byte
	Revision [32]byte
	Seeded   bool
}
