package formats

import "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"

type ReadResult struct {
	Found   bool
	Entries *values.Value
}
type EditResult struct {
	Text            string
	Changed         bool
	Replaced        bool
	CreatedBucket   bool
	CreatedRootKeys []string
	Reason          string
	Residue         string
	DroppedRootKeys []string
}

// Family owns syntax and text preservation, never ownership or disk effects.
type Family interface {
	Read(string, []string) (ReadResult, error)
	Insert(string, []string, string, *values.Value) (EditResult, error)
	Replace(string, []string, string, *values.Value) (EditResult, error)
	Remove(string, []string, string) (EditResult, error)
	Parseable(string) error
}
type RootKeys interface {
	HasRootKey(string, string) bool
	EnsureRootKey(string, string, *values.Value) (string, bool, error)
	DropRootKeys(string, []string, *values.Value) (string, []string, error)
}
