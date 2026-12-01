// Package distribution owns staged replacement and recovery eligibility.
package distribution

import "context"

type File struct {
	Path      string
	Directory bool
	SHA256    string
	Bytes     int64
}
type Files interface {
	Inventory(context.Context, string) ([]File, error)
	Copy(context.Context, string, string) error
	Rename(context.Context, string, string) error
	Remove(context.Context, string) error
}
type Release struct {
	Tag        string `json:"tag"`
	Version    string `json:"version"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
}
type Releases interface {
	List(context.Context, string) ([]Release, error)
}
type Transport interface {
	Stage(context.Context, Release, string) error
}
type StageOwner interface {
	Create(context.Context) (string, error)
	Cleanup(context.Context, string) error
}
type Artifact interface {
	Authenticate(context.Context, string) (Runtime, error)
}
type Runtime struct {
	Executable string
	SHA256     string
	Root       string
}
type Runner interface {
	Run(context.Context, Runtime, []string, string, []string) error
}
type PostInstall interface {
	Apply(context.Context, string) error
}
type Service struct {
	Files     Files
	Artifacts Artifact
	Post      PostInstall
}
type Replacement struct{ Install, Staged, Retired string }
type Outcome struct {
	proof           *cleanupProof
	Phase           string `json:"phase"`
	Retired         string `json:"retired"`
	PartialNewTree  bool   `json:"partialNewTree"`
	RestoreComplete bool   `json:"restoreComplete"`
	CleanupEligible bool   `json:"cleanupEligible"`
	CleanupWarning  string `json:"cleanupWarning,omitempty"`
	AtomicSwap      bool   `json:"atomicSwap"`
}

type cleanupProof struct{ retired, install string }
