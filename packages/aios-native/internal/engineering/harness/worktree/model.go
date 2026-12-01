package worktree

import "sync"

type Options struct {
	Enabled                     bool
	Session, Objective, BaseRef string
}
type FinalizeOptions struct {
	Status                         string
	PreserveOnChange, ForceCleanup bool
}
type View struct {
	Enabled       bool   `json:"enabled"`
	BaseRef       string `json:"baseRef"`
	Path          string `json:"path"`
	WorkspacePath string `json:"workspacePath"`
	Preserved     bool   `json:"preserved"`
	CleanupReason string `json:"cleanupReason"`
	InitialHead   string `json:"initialHead"`
	Session       string `json:"sessionId"`
	Objective     string `json:"objective"`
	handle        *ownedTree
}
type Changes struct {
	Changed     bool   `json:"changed"`
	Dirty       bool   `json:"hasDirtyFiles"`
	HeadChanged bool   `json:"headChanged"`
	Status      string `json:"statusShort"`
	Head        string `json:"currentHead"`
}
type ownedTree struct {
	manager                      *Manager
	root, path, workspace, nonce string
	removed                      bool
}
type Manager struct {
	Git  GitPort
	Temp string
	mu   sync.Mutex
}

func NewManager(git GitPort, temp string) *Manager { return &Manager{Git: git, Temp: temp} }
