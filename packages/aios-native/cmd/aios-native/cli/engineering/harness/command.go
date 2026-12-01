// Package harness adapts CLI options to the solo Go application.
package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"io"
	"math"
	"strconv"
	"strings"
)

type Config struct {
	Application domain.Application
	Output      io.Writer
}

func parseInt(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	end := 0
	for n, r := range raw {
		if n == 0 && (r == '+' || r == '-') {
			end = n + 1
			continue
		}
		if r < '0' || r > '9' {
			break
		}
		end = n + 1
	}
	if end == 0 {
		return 0, fmt.Errorf("not an integer")
	}
	return strconv.Atoi(raw[:end])
}
func Parse(args []string) (domain.Options, bool, error) {
	o := domain.Options{Subcommand: "run", Provider: "codex", Profile: "standard", Transport: "one-shot", BaseRef: "HEAD", MaxIterations: 20}
	help := false
	unattended, safe := false, true
	q := scheduling.DefaultQuota()
	c := scheduling.DefaultCadence()
	quiet := 3.0
	if len(args) > 0 {
		switch args[0] {
		case "run", "resume", "status", "stop", "dashboard":
			o.Subcommand = args[0]
			args = args[1:]
		}
	}
	stringFlags := map[string]*string{"--objective": &o.Objective, "--session": &o.Session, "--workspace": &o.Workspace, "--provider": &o.Provider, "--profile": &o.Profile, "--transport": &o.Transport, "--reason": &o.Reason}
	for n := 0; n < len(args); n++ {
		token := args[n]
		value := ""
		explicit := false
		if i := strings.IndexByte(token, '='); i >= 0 {
			value = token[i+1:]
			token = token[:i]
			explicit = true
		}
		take := func() bool {
			if explicit {
				return true
			}
			if n+1 >= len(args) {
				return false
			}
			n++
			value = args[n]
			return true
		}
		if dst, ok := stringFlags[token]; ok {
			if !take() {
				return o, true, nil
			}
			*dst = value
			continue
		}
		switch token {
		case "--help", "-h":
			help = true
		case "--json":
			o.JSON = true
		case "--dry-run":
			o.DryRun = true
		case "--worktree":
			o.Worktree = true
		case "--unattended":
			unattended = true
		case "--no-safe-bypass":
			safe = false
		case "--hooks", "--no-hooks":
			enabled := token == "--hooks"
			o.Hooks = &enabled
		case "--max-iterations":
			if !take() {
				return o, true, nil
			}
			v, err := parseInt(value)
			if err != nil || v <= 0 {
				return o, false, fmt.Errorf("--max-iterations must be a positive integer")
			}
			o.MaxIterations = v
		case "--quiet-threshold":
			if !take() {
				return o, true, nil
			}
			v, err := parseInt(value)
			if err != nil || v <= 0 {
				return o, false, fmt.Errorf("--quiet-threshold must be a positive integer")
			}
			quiet = float64(v)
		case "--quota", "--cadence-base-ms", "--cadence-max-ms":
			if !take() {
				return o, true, nil
			}
			v, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || token == "--quota" && v == 0 {
				return o, false, fmt.Errorf("%s must be a positive number", token)
			}
			switch token {
			case "--quota":
				q.ComputeQuota = v
			case "--cadence-base-ms":
				c.Base = v
			case "--cadence-max-ms":
				c.Max = v
			}
		case "--base-ref":
			if !take() {
				return o, true, nil
			} // Source declares but does not map this run flag.
		case "--turn-timeout-ms":
			if !take() {
				return o, true, nil
			}
			v, err := parseInt(value)
			if err != nil || v < 1000 || v > 21600000 {
				return o, false, fmt.Errorf("--turn-timeout-ms must be an integer between 1000 and 21600000")
			}
			o.TurnTimeoutMS = int64(v)
		}
	}
	if o.Transport != "one-shot" && o.Transport != "rpc" {
		return o, false, fmt.Errorf("--transport must be one-shot or rpc")
	}
	if unattended {
		q.Enabled = true
		c.Enabled = true
		if err := q.Validate(); err != nil {
			return o, false, err
		}
		if err := c.Validate(); err != nil {
			return o, false, err
		}
		o.Pacing = &lifecycle.Pacing{Quota: q, Cadence: c, Quiet: &quiet, SafeBypass: safe}
	}
	return o, help, nil
}
func Run(ctx context.Context, args []string, c Config) (runErr error) {
	o, help, err := Parse(args)
	if err != nil {
		return err
	}
	if c.Output == nil {
		c.Output = io.Discard
	}
	if help {
		_, err = fmt.Fprintln(c.Output, "Usage: aios harness <run|resume|status|stop|dashboard> [options]")
		return err
	}
	if c.Application.Port == nil {
		host, err := journalHost(o.Workspace)
		if err != nil {
			return err
		}
		defer func() { runErr = errors.Join(runErr, host.Close()) }()
		c.Application = host.Application()
	}
	result, err := c.Application.Command(ctx, o)
	if err != nil {
		return err
	}
	value := result.Status
	if result.Result != nil {
		value = result.Result
	}
	if value != nil {
		if o.JSON {
			err = json.NewEncoder(c.Output).Encode(value)
		} else {
			_, err = fmt.Fprintf(c.Output, "AIOS Harness: %v\n", value)
		}
	}
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return statusError(result.ExitCode)
	}
	return nil
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("harness exited %d", e) }
func (e statusError) ExitCode() int { return int(e) }
