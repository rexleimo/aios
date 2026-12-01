package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

const InputLimit = 8 * 1024 * 1024
const OutputLimit = 16 * 1024 * 1024
const diagnosticLimit = 64 * 1024

// Config identifies the external Rex product, never executable JavaScript supplied
// by a request. Args precede the public api command (for example, the Rex JS bin).
type Config struct {
	Executable   string
	Args         []string
	Root         string
	Timeout      time.Duration
	PublicErrors bool
}

type Client struct {
	config Config
}

func NewClient(config Config) (*Client, error) {
	if strings.TrimSpace(config.Executable) == "" || strings.TrimSpace(config.Root) == "" {
		return nil, errors.New("Rex executable and workspace root are required")
	}
	root, err := filepath.Abs(config.Root)
	if err != nil {
		return nil, fmt.Errorf("resolve Rex workspace: %w", err)
	}
	config.Root = root
	config.Args = append([]string(nil), config.Args...)
	if config.Timeout < 0 {
		return nil, errors.New("Rex timeout cannot be negative")
	}
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	return &Client{config: config}, nil
}

// Call preserves Rex records as JSON. Selection, evidence validation and workflow
// transitions remain in the external Rex product; this client owns transport only.
func (c *Client) Call(parent context.Context, operation string, params any) (json.RawMessage, error) {
	if strings.TrimSpace(operation) == "" {
		return nil, errors.New("Rex operation is required")
	}
	input, err := encodeRequest(operation, params)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, c.config.Timeout)
	defer cancel()
	stdout := &capture{limit: OutputLimit, cancel: cancel}
	stderr := &capture{limit: diagnosticLimit, cancel: cancel}
	args := append(append([]string(nil), c.config.Args...), "api", "--root", c.config.Root)
	if c.config.PublicErrors {
		args = append(args, "--public-errors")
	}
	cmd, cleanup, err := process.Start(ctx, process.Spec{
		Path: c.config.Executable, Args: args, Cwd: c.config.Root, Input: input,
	}, stdout, stderr)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("start external Rex: %w", err)
	}
	defer cleanup()
	waitErr := cmd.Wait()
	if stdout.exceeded || stderr.exceeded {
		return nil, errors.New("external Rex exceeded its output limit")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	response, err := decodeResponse(stdout.data, operation)
	if err != nil {
		// 中文注释：诊断和原始响应可能含凭据或令牌；传输错误只报告结构，不拼接子进程输出。
		return nil, fmt.Errorf("external Rex protocol: %w", err)
	}
	if !*response.OK {
		if waitErr == nil {
			return nil, errors.New("external Rex returned an error with a successful exit status")
		}
		return nil, response.Error
	}
	if waitErr != nil {
		var exit *exec.ExitError
		if errors.As(waitErr, &exit) {
			return nil, fmt.Errorf("external Rex exited with status %d despite a successful response", exit.ExitCode())
		}
		return nil, errors.New("external Rex did not finish its response cleanly")
	}
	return response.Result, nil
}
