// Package update composes authenticated native replacement with the distribution owner.
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	process "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/process"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

type Config struct {
	Releases                                   d.Releases
	Transport                                  d.Transport
	Artifacts                                  d.Artifact
	Files                                      d.Files
	Runner                                     d.Runner
	Repo, TempRoot, ProjectRoot, GitExecutable string
	Environment                                []string
	Output, Error                              io.Writer
	// RelocateCWD is enabled only by the dedicated CLI process, never shared MCP.
	RelocateCWD bool
}

type Service struct{ config Config }

func New(c Config) *Service {
	if c.Repo == "" {
		c.Repo = "rexleimo/aios"
	}
	if c.Releases == nil {
		c.Releases = GitHub{}
	}
	if c.Transport == nil {
		c.Transport = GitHub{Repo: c.Repo}
	}
	if c.Artifacts == nil {
		c.Artifacts = adapter.NativeRuntime{}
	}
	if c.Files == nil {
		c.Files = adapter.Store{}
	}
	if c.Runner == nil {
		c.Runner = &RuntimeRunner{Owner: &process.Reexec{Artifacts: c.Artifacts, Output: c.Output, Error: c.Error}, ProjectRoot: c.ProjectRoot}
	}
	if c.Environment == nil {
		c.Environment = os.Environ()
	}
	return &Service{config: c}
}

func (s *Service) Check(ctx context.Context, install string) (d.UpdatePlan, error) {
	raw, err := os.ReadFile(filepath.Join(install, "VERSION"))
	if err != nil {
		return d.UpdatePlan{}, err
	}
	return d.CheckUpdate(ctx, s.config.Releases, s.config.Repo, strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff")))
}

type stages struct {
	base  string
	owned map[string]bool
}

func (s *stages) Create(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	name, err := os.MkdirTemp(s.base, "aios-native-update-")
	if err == nil {
		s.owned[name] = true
	}
	return name, err
}
func (s *stages) Cleanup(ctx context.Context, name string) error {
	if !s.owned[name] {
		return fmt.Errorf("update stage not owned: %s", name)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.RemoveAll(name)
}

// Apply leaves the distribution owner's recovery tree on placement/restore
// failure. A post-install failure keeps the new tree and restored user data.
func (s *Service) Apply(ctx context.Context, install string, o l.Options) (err error) {
	if err = ctx.Err(); err != nil {
		return err
	}
	if o.DryRun {
		return nil
	}
	install, err = filepath.Abs(install)
	if err != nil {
		return err
	}
	if _, e := os.Lstat(filepath.Join(install, ".git")); e == nil {
		return s.git(ctx, install, o)
	} else if !os.IsNotExist(e) {
		return e
	}
	plan, err := s.Check(ctx, install)
	if err != nil {
		return err
	}
	if !plan.Available {
		if s.config.Output != nil {
			fmt.Fprintf(s.config.Output, "[info] installed %s is not older than newest stable release %s\n", plan.Current, plan.Release.Version)
		}
		return s.post(ctx, install, o)
	}
	owner := &stages{base: s.config.TempRoot, owned: map[string]bool{}}
	stage, err := d.Stage(ctx, owner, s.config.Transport, s.config.Artifacts, plan.Release)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, owner.Cleanup(context.WithoutCancel(ctx), stage)) }()
	// Retired must be a sibling: rename cannot silently cross volumes. The nonce
	// comes from our exclusively created stage; never sweep a prefix or old Temp.
	retired := filepath.Join(filepath.Dir(install), "."+filepath.Base(install)+"-retired-"+filepath.Base(stage))
	current, err := os.Getwd()
	if err != nil {
		return err
	}
	if inside(install, current) {
		if !s.config.RelocateCWD {
			return fmt.Errorf("native update process cwd is inside installation; launcher must relocate before replacement")
		}
		outside := s.config.TempRoot
		if outside == "" {
			outside = os.TempDir()
		}
		if inside(install, outside) {
			outside = filepath.Dir(install)
		}
		if inside(install, outside) {
			return fmt.Errorf("outside-install process cwd unavailable")
		}
		if err = os.Chdir(outside); err != nil {
			return err
		}
	}
	replace := d.Service{Files: s.config.Files, Artifacts: s.config.Artifacts}
	_, err = replace.Replace(ctx, d.Replacement{Install: install, Staged: stage, Retired: retired})
	if err != nil {
		return err
	}
	return s.post(ctx, install, o)
}

func inside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

func (s *Service) post(ctx context.Context, install string, o l.Options) error {
	if o.DryRun {
		return nil
	}
	cwd := s.config.ProjectRoot
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return err
		}
	}
	if inside(install, cwd) {
		cwd = filepath.Dir(install)
	}
	return d.Reexec(ctx, s.config.Artifacts, s.config.Runner, install, cwd, arguments(o), s.config.Environment)
}

func arguments(o l.Options) []string {
	args := []string{"--yes"}
	for _, f := range []struct{ name, value string }{{"--components", strings.Join(o.Components, ",")}, {"--client", o.Client}, {"--scope", o.Scope}, {"--mode", o.WrapMode}, {"--install-mode", o.InstallMode}, {"--token-profile", o.TokenProfile}, {"--rex-projection-mode", o.RexProjectionMode}, {"--skills", strings.Join(o.Skills, ",")}} {
		if f.value != "" {
			args = append(args, f.name, f.value)
		}
	}
	for _, f := range []struct {
		name string
		set  bool
	}{{"--force", o.Force}, {"--skip-doctor", o.SkipDoctor}, {"--skip-playwright-install", o.SkipPlaywrightInstall}, {"--adopt-legacy-superpowers", o.AdoptLegacySuperpowers}, {"--apply-client-cost-settings", o.ApplyClientCostSettings}} {
		if f.set {
			args = append(args, f.name)
		}
	}
	return args
}
