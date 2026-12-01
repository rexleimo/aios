package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/interception"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/proxy"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

type proxyOptions struct {
	workspace, session, host string
	spec                     process.Spec
}

func parseProxyOptions(args []string) (proxyOptions, error) {
	workspace, err := os.Getwd()
	if err != nil {
		return proxyOptions{}, err
	}
	session := os.Getenv("AIOS_SESSION_ID")
	if session == "" {
		session = "default"
	}
	options := proxyOptions{workspace: workspace, session: session, host: "generic-mcp"}
	for len(args) > 0 {
		if args[0] == "--" {
			if len(args) < 2 {
				return proxyOptions{}, errors.New("MCP proxy command is required")
			}
			options.spec.Path, options.spec.Args = args[1], args[2:]
			return options, nil
		}
		if len(args) < 2 {
			return proxyOptions{}, &usageError{command: "proxy [--workspace PATH] [--session ID] [--host HOST] -- COMMAND [ARGS...]"}
		}
		switch args[0] {
		case "--workspace":
			options.workspace = args[1]
		case "--session":
			options.session = args[1]
		case "--host":
			options.host = args[1]
		default:
			return proxyOptions{}, &usageError{command: "proxy [--workspace PATH] [--session ID] [--host HOST] -- COMMAND [ARGS...]"}
		}
		args = args[2:]
	}
	return proxyOptions{}, errors.New("MCP proxy command is required")
}

func runProxy(ctx context.Context, args []string, input io.ReadCloser, output io.Writer) error {
	options, err := parseProxyOptions(args)
	if err != nil {
		return err
	}
	config := proxy.Config{
		Spec: options.spec, Input: input, Output: output, Error: os.Stderr,
		Transform: func(ctx context.Context, request, response []byte) ([]byte, error) {
			envelope := struct {
				Request   json.RawMessage `json:"request"`
				Response  json.RawMessage `json:"response"`
				SessionID string          `json:"sessionId"`
				Host      string          `json:"host"`
				Metrics   map[string]bool `json:"metrics"`
			}{request, response, options.session, options.host, map[string]bool{"enabled": os.Getenv("AIOS_INTERCEPTION_METRICS") != "0"}}
			data, err := text16.Marshal(envelope)
			if err != nil {
				return nil, err
			}
			return interception.Transform(ctx, "mcp-response", data, options.workspace)
		},
	}
	// The installed Shell and proxy share one binary. Keep their idle transport
	// in this process instead of retaining another worker and MCP process.
	if len(options.spec.Args) == 1 && options.spec.Args[0] == "shell" && ownExecutable(options.spec.Path) {
		config.Start = startBuiltinShell
	}
	return proxy.Run(ctx, config)
}

func ownExecutable(command string) bool {
	executable, err := os.Executable()
	if err != nil {
		return false
	}
	resolved, err := exec.LookPath(command)
	if err != nil {
		return false
	}
	current, err := os.Stat(executable)
	if err != nil {
		return false
	}
	upstream, err := os.Stat(resolved)
	return err == nil && os.SameFile(current, upstream)
}

func startBuiltinShell(ctx context.Context) (*proxy.Upstream, error) {
	upstreamInput, input := io.Pipe()
	output, upstreamOutput := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := mcp.Serve(ctx, upstreamInput, upstreamOutput, shell.Execute)
		_ = upstreamInput.Close()
		_ = upstreamOutput.CloseWithError(err)
		done <- err
	}()
	var once sync.Once
	return &proxy.Upstream{
		Input: input, Output: output, Wait: func() error { return <-done },
		Close: func() {
			once.Do(func() {
				_ = input.Close()
				_ = upstreamInput.Close()
				_ = upstreamOutput.Close()
			})
		},
	}, nil
}
