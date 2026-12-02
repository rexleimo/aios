package entry

import (
	"context"
	"errors"
	"fmt"
	"io"
	nethttp "net/http"
	"os"
	"path/filepath"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/clients"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	skillfiles "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem/skills"
	httpadapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/http"
	processadapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/process"
	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/clients"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/integrations"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/codemap"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/assets"
)

func RunClientManagement(ctx context.Context, args []string, output io.Writer, options adapter.Options) error {
	manager, err := adapter.New(options)
	var result *v.Value
	if err == nil {
		var value *v.Value
		switch {
		case len(args) == 1 && args[0] == "inventory":
			value, err = manager.Inventory(ctx)
			if err == nil {
				result = v.NewObject(v.Field("ok", v.NewBool(true)), v.Field("clients", value))
			}
		case len(args) == 2 && args[0] == "preview-update":
			value, err = manager.PreviewUpdate(ctx, args[1])
			if err == nil {
				result = v.NewObject(v.Field("ok", v.NewBool(true)), v.Field("preview", value))
			}
		case len(args) == 5 && args[0] == "update" && args[2] == "--confirm" && args[3] == "--expected-revision":
			value, err = manager.UpdateConfirmed(ctx, v.NewObject(v.Field("client", v.NewString(args[1])), v.Field("confirm", v.NewBool(true)), v.Field("expectedRevision", v.NewString(args[4]))))
			if err == nil {
				result = v.NewObject(v.Field("ok", v.NewBool(true)), v.Field("result", value))
			}
		default:
			err = &app.Error{Code: "INVALID_REQUEST", Message: "Use inventory, preview-update <client>, or update <client> --confirm --expected-revision <revision>."}
		}
	}
	failed := err != nil
	if failed {
		fault := v.NewObject(v.Field("code", v.NewString("CLIENT_MANAGEMENT_FAILED")), v.Field("message", v.NewString("Client management failed safely.")))
		var typed *app.Error
		if errors.As(err, &typed) {
			fault.Set("code", v.NewString(typed.Code))
			fault.Set("message", v.NewString(adapter.Redact(typed.Message)))
			if typed.LockRetained {
				fault.Set("lockRetained", v.NewBool(true))
			}
			if typed.Output != "" {
				fault.Set("output", v.NewString(adapter.Redact(typed.Output)))
			}
		}
		result = v.NewObject(v.Field("ok", v.NewBool(false)), v.Field("error", fault))
	}
	raw, encodeErr := result.Encode("", false)
	if encodeErr != nil {
		return encodeErr
	}
	if _, writeErr := output.Write(append(raw, '\n')); writeErr != nil {
		return writeErr
	}
	if failed {
		return clientExit{}
	}
	return nil
}

type clientExit struct{}

func (clientExit) Error() string { return "" }
func (clientExit) ExitCode() int { return 1 }
func DefaultClientManagement() adapter.Options {
	return adapter.Options{Env: os.Environ(), NodePath: os.Getenv("AIOS_EXTERNAL_CLIENT_NODE")}
}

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

func NewIntegration() *integrations.Service { return NewIntegrationWithHTTP(nil) }
func NewIntegrationWithHTTP(client *nethttp.Client) *integrations.Service {
	return &integrations.Service{Files: filesystem.IntegrationStore{}, HTTP: httpadapter.IntegrationHTTP{Client: client}}
}

func NewProjection() *projections.Service {
	return &projections.Service{Files: filesystem.ProjectionStore{}}
}

func NewSkillSync(cwd string, output io.Writer) *skills.Service {
	return &skills.Service{Files: skillfiles.Store{CWD: cwd, IO: output}, IO: output}
}
