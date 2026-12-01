package registry

import j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"

type Snapshot struct {
	Document j.Value
	File     string
	Text     []byte
	Revision [32]byte
	Seeded   bool
}
