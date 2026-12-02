// Package surfaces binds public lifecycle commands to native applications.
package surfaces

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	producer "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers"
	initialization "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
	nativesource "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source"
	state "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/install-state"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
	projections "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	surface "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/surface"
)

type Config struct {
	ProjectRoot, InstallRoot string
	Output, Error            io.Writer
	Input                    io.ReadCloser
	Lifecycle                *l.Service
	Doctor                   *d.Service
	Update                   UpdatePort
	Owners                   *producer.Config
	Initializer              l.InitPort
	Initialization           *initialization.Config
	ProjectionRuntime        nativesource.Runtime
}
type exitError struct{ code int }

func (e exitError) Error() string { return "" }
func (e exitError) ExitCode() int { return e.code }
func Run(ctx context.Context, command string, args []string, c Config) (err error) {
	if command == "verify" {
		command = "doctor"
	}
	p, err := parse(command, args)
	if err != nil {
		return err
	}
	if p.help {
		_, err = fmt.Fprintf(c.Output, "Usage: aios %s [options]\n", command)
		return err
	}
	project := c.ProjectRoot
	if p.project != "" {
		project, err = filepath.Abs(p.project)
		if err != nil {
			return err
		}
	}
	install := c.InstallRoot
	if install == "" {
		install = project
	}
	adapter := workflowAdapter{root: install, config: surface.Config{}}
	progress := state.State{StateRoot: os.Getenv("AIOS_PROJECT_STATE_DIR")}
	service := l.Service{ProjectRoot: project, Reader: progress, Writer: progress, Workflow: adapter, Output: c.Output}
	var defaultInit *commandInitializer
	if c.Lifecycle == nil {
		service.Init = c.Initializer
		if command == "init" && !p.options.DryRun && service.Init == nil {
			if _, normalizeErr := l.Normalize(p.options, false); normalizeErr != nil {
				return normalizeErr
			}
			config := initialization.Config{}
			if c.Initialization != nil {
				config = *c.Initialization
			}
			config.InstallRoot, config.Workspace = install, project
			config.All = config.All || p.initAll
			if p.initAgent != "" {
				config.Agent = p.initAgent
			}
			config.YesCompressionTools = config.YesCompressionTools || p.yesCompressionTools || p.options.Yes
			config.YesHeadroomMCP = config.YesHeadroomMCP || p.yesHeadroomMCP || p.options.Yes
			config.PiCompatSelfHeal = config.PiCompatSelfHeal || p.piCompatSelfHeal
			if config.Workflow == nil {
				config.Workflow = adapter
			}
			if config.ToolConsent == nil && c.Input != nil {
				consentOutput := c.Output
				if p.json {
					consentOutput = c.Error
					if consentOutput == nil {
						consentOutput = io.Discard
					}
				}
				config.ToolConsent = &commandConsent{input: c.Input, reader: bufio.NewReader(c.Input), output: consentOutput}
			}
			config.Output, config.Warning = c.Output, c.Error
			if p.json {
				config.Output = io.Discard
			}
			owner, createErr := initialization.New(config)
			if createErr != nil {
				return createErr
			}
			defer func() { err = errors.Join(err, owner.Close()) }()
			defaultInit = &commandInitializer{owner: owner}
			service.Init = defaultInit
		}
		if !p.options.DryRun && (command != "uninstall" || p.options.Yes) {
			owners := producer.Config{}
			if c.Owners != nil {
				owners = *c.Owners
			}
			owners.InstallRoot, owners.ProjectRoot, owners.Output = install, project, c.Output
			if owners.Native == nil {
				owners.Native = producer.NativeProjection{Source: commandProjectionSource{config: nativesource.Config{SourceRoot: install, TargetRoot: project, Home: owners.Home, Homes: owners.Homes, Environment: owners.Environment, Runtime: c.ProjectionRuntime}}, Application: entry.NewProjection()}
			}
			service.Components = producer.New(owners)
		}
	}
	if c.Lifecycle != nil {
		service = *c.Lifecycle
		service.ProjectRoot = project
		service.Output = c.Output
	}
	if p.json {
		service.Output = io.Discard
	}
	var result any
	switch command {
	case "setup":
		result, err = service.Setup(ctx, p.options)
	case "init":
		result, err = service.Initialize(ctx, p.options)
		if defaultInit != nil && p.json {
			message := ""
			if err != nil {
				message = err.Error()
			}
			writeErr := json.NewEncoder(c.Output).Encode(struct {
				Plan           any                   `json:"plan"`
				Initialization initialization.Report `json:"initialization"`
				Error          string                `json:"error,omitempty"`
			}{Plan: result, Initialization: defaultInit.report, Error: message})
			return errors.Join(err, writeErr)
		}
	case "uninstall":
		result, err = service.Uninstall(ctx, p.options)
	case "update":
		return runUpdate(ctx, p, c, service, install)
	case "doctor":
		doctor := d.Service{Workflow: adapter, Output: c.Output}
		if c.Doctor != nil {
			doctor = *c.Doctor
			doctor.Output = c.Output
		}
		if p.json {
			doctor.Output = io.Discard
		}
		p.doctor.Disabled = strings.Split(os.Getenv("AIOS_DISABLED_GATES"), ",")
		var report d.Result
		report, err = doctor.Run(ctx, p.doctor)
		result = report
		if err == nil && p.json {
			if err = json.NewEncoder(c.Output).Encode(result); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		if report.ExitCode != 0 {
			return exitError{report.ExitCode}
		}
		return nil
	default:
		return fmt.Errorf("unknown surfaces command: %s", command)
	}
	if err != nil {
		return err
	}
	if p.json {
		return json.NewEncoder(c.Output).Encode(result)
	}
	return nil
}

type commandInitializer struct {
	owner  *initialization.Service
	report initialization.Report
}

func (i *commandInitializer) Initialize(ctx context.Context, o l.Options) error {
	var err error
	i.report, err = i.owner.Run(ctx, o)
	return err
}

type commandProjectionSource struct{ config nativesource.Config }

func (s commandProjectionSource) Plan(ctx context.Context, o l.Options, mode string) ([]projections.ClientProjection, error) {
	owner, err := nativesource.New(s.config)
	if err != nil {
		return nil, err
	}
	return owner.Plan(ctx, o, mode)
}
func (s commandProjectionSource) Inspect(ctx context.Context, o l.Options) error {
	owner, err := nativesource.New(s.config)
	if err != nil {
		return err
	}
	return owner.Inspect(ctx, o)
}

type commandConsent struct {
	input  io.ReadCloser
	reader *bufio.Reader
	output io.Writer
	mu     sync.Mutex
}

func (c *commandConsent) Confirm(ctx context.Context, prompt string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if _, err := fmt.Fprint(c.output, prompt); err != nil {
		return "", err
	}
	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { defer close(closed); _ = c.input.Close() })
	defer func() {
		if !stop() {
			<-closed
		}
	}()
	answer, err := c.reader.ReadString('\n')
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil && !(errors.Is(err, io.EOF) && answer != "") {
		return "", err
	}
	return answer, nil
}
