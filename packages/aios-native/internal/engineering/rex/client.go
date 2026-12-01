package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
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

// ResolveRoot locates an AIOS installation root whose external rex-harness
// supports the public JSON API (`bin/rex-harness.mjs` and `src/cli/api.mjs`).
// Explicit preferred root and AIOS_ROOT_DIR are checked first, followed by the
// workspace (including a git worktree's main checkout) and the current binary's
// installation tree. Falls back cleanly when no candidate exposes `api.mjs`.
func ResolveRoot(preferred, workspace string) string {
	candidates := []string{}
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		for _, existing := range candidates {
			if existing == dir {
				return
			}
		}
		candidates = append(candidates, dir)
	}
	add(preferred)
	add(os.Getenv("AIOS_ROOT_DIR"))
	if root := findRexRoot(workspace); root != "" {
		add(root)
	}
	if exe, err := os.Executable(); err == nil {
		if root := findRexRoot(filepath.Dir(exe)); root != "" {
			add(root)
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			if root := findRexRoot(filepath.Dir(resolved)); root != "" {
				add(root)
			}
		}
	}
	for _, dir := range candidates {
		if HasPublicAPI(dir) {
			return dir
		}
	}
	if preferred != "" {
		return preferred
	}
	if env := os.Getenv("AIOS_ROOT_DIR"); env != "" {
		return env
	}
	return workspace
}

// HasPublicAPI reports whether dir contains an external rex-harness installation
// that provides the schema-version-1 public JSON API subcommand.
func HasPublicAPI(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	for _, rel := range []string{
		filepath.Join("rex-harness", "bin", "rex-harness.mjs"),
		filepath.Join("rex-harness", "src", "cli", "api.mjs"),
	} {
		info, err := os.Stat(filepath.Join(dir, rel))
		if err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

func findRexRoot(start string) string {
	start = strings.TrimSpace(start)
	if start == "" {
		return ""
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		if HasPublicAPI(dir) {
			return dir
		}
		if mainRoot := worktreeMainRoot(dir); mainRoot != "" && HasPublicAPI(mainRoot) {
			return mainRoot
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func worktreeMainRoot(dir string) string {
	dotGit := filepath.Join(dir, ".git")
	info, err := os.Stat(dotGit)
	if err != nil || info.IsDir() {
		return ""
	}
	raw, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(raw))
	const prefix = "gitdir:"
	if !strings.HasPrefix(line, prefix) {
		return ""
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	gitDir = filepath.Clean(gitDir)
	if filepath.Base(filepath.Dir(gitDir)) != "worktrees" {
		return ""
	}
	commonGit := filepath.Dir(filepath.Dir(gitDir))
	return filepath.Dir(commonGit)
}
