package codemap

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Files interface {
	Exists(string) bool
	Read(context.Context, string) ([]byte, error)
	Write(context.Context, string, []byte) error
	ModifiedMillis(string) (float64, bool)
}
type CommandResult struct {
	Status                                    int
	Stdout, Stderr                            string
	ReadersJoined, InputJoined, OwnedTreeGone bool
}
type Commands interface {
	Exists(context.Context, string) bool
	Capture(context.Context, string, []string, string) (CommandResult, error)
}
type SkillSync interface {
	Sync(context.Context, string) (*v.Value, error)
}
type TargetDeclaration struct {
	ClientKey, Format, Namespace, Relative string
	CreateIfMissing                        bool
}
type InstructionFile struct {
	ClientKeys []string
	FileName   string
}
type Declarations struct {
	Section, Plugin  string
	Targets          []TargetDeclaration
	InstructionFiles []InstructionFile
}
type Service struct {
	Files        Files
	Commands     Commands
	Documents    *c.Service
	Skills       SkillSync
	Clock        c.Clock
	RootDir, CWD string
	Env, Homes   map[string]string
	IO           io.Writer
	Declarations Declarations
}
type Result struct {
	Status      string          `json:"status"`
	ProjectRoot string          `json:"projectRoot"`
	Reason      string          `json:"reason,omitempty"`
	Processes   []CommandResult `json:"-"`
}
type InstallRequest struct {
	ProjectRoot, Client string
	DryRun              bool
}

func (s *Service) log(format string, args ...any) {
	if s.IO != nil {
		_, _ = fmt.Fprintf(s.IO, format+"\n", args...)
	}
}
func Enabled(env map[string]string) bool {
	raw := text16.RootLower(text16.TrimSpace(env["AIOS_CODEMAP_AUTO_INSTALL"]))
	switch raw {
	case "0", "false", "no", "off", "disabled":
		return false
	}
	return true
}
func (s *Service) project(workspace string) string {
	if workspace == "" {
		return filepath.Clean(s.CWD)
	}
	if filepath.IsAbs(workspace) {
		return filepath.Clean(workspace)
	}
	return filepath.Join(s.CWD, workspace)
}
func (s *Service) Ready(ctx context.Context, workspace string) bool {
	root := s.project(workspace)
	raw, err := s.Files.Read(ctx, filepath.Join(root, ".aios", "codemap.json"))
	if err != nil {
		return false
	}
	state, err := v.Parse(raw)
	return err == nil && state.Truthy() && s.Files.Exists(filepath.Join(root, ".code-review-graph"))
}
func (s *Service) Ensure(ctx context.Context, workspace string) Result {
	root := s.project(workspace)
	result := Result{ProjectRoot: root}
	if !Enabled(s.Env) {
		result.Status = "disabled"
		return result
	}
	if s.Ready(ctx, root) {
		result.Status = "ready"
		return result
	}
	s.log("[codemap] code-review-graph not installed for %s; installing…", root)
	processes, err := s.Install(ctx, InstallRequest{ProjectRoot: root, Client: "all"})
	result.Processes = processes
	if err != nil {
		result.Status = "failed"
		result.Reason = err.Error()
		s.log("[warn] code-review-graph auto-install skipped: %s", result.Reason)
		return result
	}
	if !s.Ready(ctx, root) {
		result.Status = "failed"
		result.Reason = "post-install check still not ready"
		s.log("[codemap] install finished but graph/state still missing; continuing without code-review-graph")
		return result
	}
	s.log("[codemap] code-review-graph installed")
	result.Status = "installed"
	return result
}

// Execution's turn.Options stays in Execution. Its structural callback maps only
// options.Workspace to this API, while constructor binds caller CWD/env/root/home.
// Source startup never throws: disabled, readiness and install failures return nil.
func (s *Service) EnsureCodemap(ctx context.Context, workspace string) error {
	s.Ensure(ctx, workspace)
	return nil
}
func ParseDeclarations(raw []byte) (Declarations, error) {
	var data Declarations
	err := json.Unmarshal(raw, &data)
	return data, err
}
