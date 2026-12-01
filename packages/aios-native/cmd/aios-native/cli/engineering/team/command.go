package team

import (
	"context"
	"errors"
	"fmt"
	clioptions "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/options"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"os"
	"strings"
)

type Config struct {
	Workspace, Installation string
	Output, Error           io.Writer
	Application             domain.Application
	// Scenarios supplies explicit fixture producer ports; ordinary SDK defaults
	// remain authoritative when this composition is absent.
	Scenarios *scenario.Bindings
}

// Preserve public parser entry points while their implementation stays separate
// from command assembly, output, and business exit handling.
func Parse(command string, args []string) (domain.Options, bool, error) {
	return clioptions.Parse(command, args)
}
func ParseCandidates(args []string) (j.Value, bool, error) { return clioptions.ParseCandidates(args) }
func ParseHistory(args []string) (j.Value, bool, error)    { return clioptions.ParseHistory(args) }
func ParseStatus(args []string) (j.Value, bool, error)     { return clioptions.ParseStatus(args) }
func ParseWatchdog(args []string) (j.Value, bool, error)   { return clioptions.ParseWatchdog(args) }

func Run(ctx context.Context, command string, args []string, input io.Reader, c Config) (runErr error) {
	if c.Output == nil {
		c.Output = io.Discard
	}
	candidates := command == "team" && len(args) > 0 && args[0] == "skill-candidates"
	history := command == "team" && len(args) > 0 && args[0] == "history"
	status := command == "team" && len(args) > 0 && args[0] == "status"
	watchdog := command == "team" && len(args) > 0 && args[0] == "watchdog"
	var candidateOptions j.Value
	var o domain.Options
	var help bool
	var err error
	var assembly *collaboration.Application
	if candidates {
		candidateOptions, help, err = ParseCandidates(args[1:])
	} else if history {
		candidateOptions, help, err = ParseHistory(args[1:])
	} else if status {
		candidateOptions, help, err = ParseStatus(args[1:])
	} else if watchdog {
		candidateOptions, help, err = ParseWatchdog(args[1:])
	} else {
		o, help, err = Parse(command, args)
	}
	if err != nil {
		return err
	}
	if help {
		_, err = fmt.Fprintf(c.Output, "Usage: aios %s [options]\n", command)
		return err
	}
	if c.Application.Host == nil {
		installation := c.Installation
		if installation == "" {
			installation = os.Getenv("AIOS_ROOT_DIR")
		}
		if installation == "" {
			installation = os.Getenv("AIOS_ROOT")
		}
		if installation == "" {
			installation = c.Workspace
		}
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		assembly, err = collaboration.New(collaboration.Config{Workspace: c.Workspace, Installation: installation, Caller: execution.LaunchContext{CWD: cwd, InstallRoot: installation, Env: os.Environ()}, Output: c.Output, Error: c.Error, Subagent: c.Application})
		if err != nil {
			return err
		}
		defer func() { runErr = errors.Join(runErr, assembly.Close()) }()
		c.Application = assembly.Team
	}
	if command == "collaboration-sdk" {
		if os.Getenv("AIOS_TEAM_SCENARIO_SETUP") != "" {
			ports := scenario.Bindings{Application: assembly}
			if c.Scenarios != nil {
				ports = *c.Scenarios
				if ports.Application == nil {
					ports.Application = assembly
				}
			}
			ports.Direct = func(ctx context.Context, input io.Reader, output io.Writer) error {
				return SDK(ctx, input, output, c.Application)
			}
			return scenario.Serve(ctx, input, c.Output, ports)
		}
		return SDK(ctx, input, c.Output, c.Application)
	}
	if candidates || history || status || watchdog {
		if c.Application.Operations == nil {
			return errors.New("canonical Team operations host unavailable")
		}
		if candidateOptions.Get("providerExplicit").Bool {
			validator, ok := c.Application.Operations.(interface {
				ValidateProvider(context.Context, string) error
			})
			if !ok {
				return errors.New("canonical Team operations provider validation binding unavailable")
			}
			if err := validator.ValidateProvider(ctx, candidateOptions.Get("provider").Text); err != nil {
				return err
			}
		}
		var result application.OperationResult
		if watchdog {
			owner, ok := c.Application.Operations.(application.WatchdogPort)
			if !ok {
				return errors.New("canonical Team watchdog operations host unavailable")
			}
			result, err = owner.WatchdogRun(ctx, candidateOptions)
		} else if status {
			owner, ok := c.Application.Operations.(application.StatusPort)
			if !ok {
				return errors.New("canonical Team status operations host unavailable")
			}
			result, err = owner.Status(ctx, candidateOptions)
		} else if history {
			owner, ok := c.Application.Operations.(application.HistoryPort)
			if !ok {
				return errors.New("canonical Team history operations host unavailable")
			}
			result, err = owner.History(ctx, candidateOptions)
		} else {
			result, err = c.Application.Operations.Candidates(ctx, candidateOptions.Get("action").Text, candidateOptions)
		}
		if err != nil {
			return err
		}
		if _, err = fmt.Fprint(c.Output, text16.UTF8(result.Output)); err != nil {
			return err
		}
		if result.ExitCode != 0 {
			return &ExitError{result.ExitCode}
		}
		return nil
	}
	var result domain.Result
	if command == "work" {
		env := map[string]string{}
		for _, entry := range os.Environ() {
			if n := strings.IndexByte(entry, '='); n >= 0 {
				env[entry[:n]] = entry[n+1:]
			}
		}
		result, err = c.Application.Work(ctx, o, env)
	} else {
		result, err = c.Application.Orchestrate(ctx, o)
	}
	if err != nil {
		return err
	}
	if o.Format == "json" {
		raw, encodeErr := reporting.ReportJSON(result.Report)
		if encodeErr != nil {
			return encodeErr
		}
		_, err = fmt.Fprintln(c.Output, string(raw))
	} else {
		if result.ExitCode == 0 {
			raw, encodeErr := text16.Marshal(result.Report)
			if encodeErr != nil {
				return encodeErr
			}
			value, parseErr := j.Parse(raw)
			if parseErr != nil {
				return parseErr
			}
			text, renderErr := reporting.Render(value)
			if renderErr != nil {
				return renderErr
			}
			_, err = fmt.Fprintln(c.Output, text16.UTF8(text))
		}
	}
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return &ExitError{result.ExitCode}
	}
	return nil
}

type ExitError struct{ Code int }

// Source business exits already emit their JSON result or text warning. Keep the
// status for native main without appending an extra diagnostic to stderr.
func (e *ExitError) Error() string { return "" }
func (e *ExitError) ExitCode() int { return e.Code }
