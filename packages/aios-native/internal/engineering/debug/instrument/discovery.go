// Package instrument owns recorded-file cleanup and shell-free discovery.
package instrument

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Invocation struct {
	Program     string
	Args        []string
	Cwd         string
	Timeout     time.Duration
	MaxBuffer   int
	WindowsHide bool
	Shell       bool
}
type Result struct {
	Stdout   []byte
	ExitCode int
	Failed   bool
}
type Executor func(context.Context, Invocation) Result

func Discovery(ctx context.Context, id, workspace, cwd string, execute Executor) []string {
	if execute == nil {
		return discoverNative(ctx, id, workspace, cwd)
	}
	if runtime.GOOS != "windows" && !balanced("grep -rl 'DH:"+id+"' '"+workspace+"' --include='*.ts'") {
		return []string{}
	}
	r := execute(ctx, Invocation{Program: "grep", Args: []string{"-rl", "--include=*.ts", "--include=*.tsx", "--include=*.js", "--include=*.jsx", "--include=*.py", "--include=*.go", "--include=*.rs", "-e", "DH:" + id, "--", workspace}, Cwd: cwd, Timeout: 10000 * time.Millisecond, MaxBuffer: 1048576, WindowsHide: true, Shell: false})
	if r.Failed {
		return []string{}
	}
	out := strings.TrimSpace(string(bytes.ToValidUTF8(r.Stdout, []byte("\uFFFD"))))
	if out == "" {
		return []string{}
	}
	return strings.Split(out, "\n")
}

var discoveryExtensions = map[string]struct{}{
	".ts":  {},
	".tsx": {},
	".js":  {},
	".jsx": {},
	".py":  {},
	".go":  {},
	".rs":  {},
}

var skippedDirs = map[string]struct{}{
	".git":         {},
	"node_modules": {},
}

func discoverNative(ctx context.Context, id, workspace, cwd string) []string {
	workspace = strings.ToValidUTF8(workspace, "\uFFFD")
	if workspace == "" {
		return []string{}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	target := workspace
	relBase := ""
	if !filepath.IsAbs(workspace) && cwd != "" {
		target = filepath.Join(cwd, workspace)
		if !filepath.IsAbs(target) {
			relBase = cwd
		}
	}
	if _, err := os.Stat(target); err != nil {
		return []string{}
	}

	marker := "DH:" + id
	matcher := compileMatcher(marker)
	matches := []string{}
	_ = filepath.WalkDir(target, func(path string, entry fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return nil
		}
		if entry.IsDir() {
			if path != target {
				if _, skip := skippedDirs[entry.Name()]; skip {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if _, ok := discoveryExtensions[strings.ToLower(filepath.Ext(entry.Name()))]; !ok {
			return nil
		}
		if fileMatches(ctx, path, matcher) {
			reported := path
			if relBase != "" {
				if rel, err := filepath.Rel(relBase, path); err == nil {
					reported = rel
				}
			}
			matches = append(matches, reported)
		}
		return nil
	})
	return matches
}

func compileMatcher(marker string) func(string) bool {
	re, err := regexp.Compile(breToRE2(marker))
	if err != nil {
		return func(line string) bool {
			return strings.Contains(line, marker)
		}
	}
	return func(line string) bool {
		return re.MatchString(line) || strings.Contains(line, marker)
	}
}

// breToRE2 converts a POSIX Basic Regular Expression into Go RE2 syntax.
func breToRE2(pattern string) string {
	var out strings.Builder
	out.Grow(len(pattern) + 8)
	inClass := false
	classStart := false
	escaped := false
	startOfExpr := true

	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if inClass {
			if c == ']' && !classStart {
				inClass = false
				out.WriteByte(c)
			} else if c == '^' && classStart && i > 0 && pattern[i-1] == '[' {
				out.WriteByte(c)
			} else {
				classStart = false
				if c == '\\' {
					out.WriteString(`\\`)
				} else {
					out.WriteByte(c)
				}
			}
			startOfExpr = false
			continue
		}
		if escaped {
			escaped = false
			switch c {
			case '(', ')', '{', '}', '+', '?', '|':
				out.WriteByte(c)
				startOfExpr = c == '(' || c == '|'
			default:
				if strings.ContainsRune(`.^$*+?()[]{}|\`, rune(c)) {
					out.WriteByte('\\')
				}
				out.WriteByte(c)
				startOfExpr = false
			}
			continue
		}
		switch c {
		case '\\':
			escaped = true
		case '[':
			inClass = true
			classStart = true
			startOfExpr = false
			out.WriteByte(c)
		case '+', '?', '(', ')', '{', '}', '|':
			out.WriteByte('\\')
			out.WriteByte(c)
			startOfExpr = false
		case '^':
			if startOfExpr {
				out.WriteByte('^')
			} else {
				out.WriteString(`\^`)
			}
			startOfExpr = false
		case '$':
			if i == len(pattern)-1 || (i+2 < len(pattern) && pattern[i+1] == '\\' && (pattern[i+2] == ')' || pattern[i+2] == '|')) {
				out.WriteByte('$')
			} else {
				out.WriteString(`\$`)
			}
			startOfExpr = false
		default:
			out.WriteByte(c)
			startOfExpr = false
		}
	}
	if escaped {
		out.WriteString(`\\`)
	}
	return out.String()
}

func fileMatches(ctx context.Context, path string, match func(string) bool) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	var head [8192]byte
	n, readErr := f.Read(head[:])
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return false
	}
	if bytes.IndexByte(head[:n], 0) >= 0 {
		return false
	}
	reader := bufio.NewReader(io.MultiReader(bytes.NewReader(head[:n]), f))
	for {
		if ctx.Err() != nil {
			return false
		}
		raw, err := reader.ReadBytes('\n')
		if len(raw) > 0 {
			line := strings.TrimSuffix(strings.TrimSuffix(string(bytes.ToValidUTF8(raw, []byte("\uFFFD"))), "\n"), "\r")
			if match(line) {
				return true
			}
		}
		if err != nil {
			return false
		}
	}
}

// Only recognizes deterministic quote syntax failures of the historical fixed
// template. No expansion, command lookup or evaluation occurs.
func balanced(s string) bool {
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote = c
		}
	}
	return quote == 0 && !escaped
}

type capture struct {
	mu       sync.Mutex
	data     []byte
	limit    int
	overflow bool
	cancel   context.CancelFunc
}

func (c *capture) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(b)
	if len(c.data)+n > c.limit {
		c.overflow = true
		c.cancel()
		return n, nil
	}
	c.data = append(c.data, b...)
	return n, nil
}
func Execute(ctx context.Context, in Invocation) Result {
	ctx, cancel := context.WithTimeout(ctx, in.Timeout)
	defer cancel()
	out, errout := &capture{limit: in.MaxBuffer, cancel: cancel}, &capture{limit: in.MaxBuffer, cancel: cancel}
	command, cleanup, e := process.Start(ctx, process.Spec{Path: in.Program, Args: in.Args, Cwd: in.Cwd, Env: os.Environ()}, out, errout)
	if e != nil {
		return Result{Failed: true}
	}
	e = command.Wait()
	cleanup()
	code := 0
	if e != nil {
		var exit *exec.ExitError
		if errors.As(e, &exit) {
			code = exit.ExitCode()
		} else {
			return Result{Failed: true}
		}
	}
	return Result{Stdout: out.data, ExitCode: code, Failed: out.overflow || errout.overflow || ctx.Err() != nil}
}

var _ io.Writer = (*capture)(nil)
