package entry

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	processadapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/process"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/codemap"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/assets"
)

// All paths and environment are caller facts. Construction never installs,
// changes process environment, or touches user-global configuration.
type CodemapOptions struct {
	RootDir, CWD, HomeDir string
	Env                   map[string]string
	ClientHomeOverrides   map[string]string
	IO                    io.Writer
	Skills                codemap.SkillSync
}

func NewCodemapStartup(options CodemapOptions) (*codemap.Service, error) {
	for key, value := range map[string]string{"rootDir": options.RootDir, "cwd": options.CWD, "homeDir": options.HomeDir} {
		if !filepath.IsAbs(value) {
			return nil, fmt.Errorf("codemap %s must be an absolute platform path", key)
		}
	}
	if options.Env == nil {
		return nil, fmt.Errorf("codemap explicit environment is required")
	}
	env := map[string]string{}
	for key, value := range options.Env {
		env[key] = value
	}
	declarations, err := codemap.ParseDeclarations(assets.Codemap)
	if err != nil {
		return nil, err
	}
	documents, err := NewConfiguration()
	if err != nil {
		return nil, err
	}
	homes := ClientHomes(Invocation{HomeDir: options.HomeDir, Env: env, ClientHomeOverrides: options.ClientHomeOverrides})
	sync := options.Skills
	if sync == nil {
		sync = NewSkillSync(options.CWD, options.IO)
	}
	return &codemap.Service{Files: filesystem.CodemapStore{}, Commands: processadapter.CodemapCommands{Env: env, CWD: options.CWD}, Documents: documents, Skills: sync, RootDir: options.RootDir, CWD: options.CWD, Env: env, Homes: homes, IO: options.IO, Declarations: declarations}, nil
}
