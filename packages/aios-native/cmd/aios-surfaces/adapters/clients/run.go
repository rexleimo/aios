package clients

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"

	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type boundedOutput struct {
	mu       sync.Mutex
	bytes    []byte
	maximum  int
	overflow bool
	cancel   context.CancelFunc
}

func (b *boundedOutput) Write(raw []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.bytes)+len(raw) > b.maximum {
		b.overflow = true
		remaining := b.maximum - len(b.bytes)
		if remaining > 0 {
			b.bytes = append(b.bytes, raw[:remaining]...)
		}
		b.cancel()
	} else {
		b.bytes = append(b.bytes, raw...)
	}
	return len(raw), nil
}
func (b *boundedOutput) read() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return text16.DecodeUTF8(b.bytes), b.overflow
}
func (n *Native) Run(ctx context.Context, command app.Command, limits app.Limits) (app.Output, error) {
	if command.Shell {
		return app.Output{}, &app.Error{Code: "PROCESS_FAILED", Message: "Client process failed or exceeded its time/output limit."}
	}
	deadline, cancel := context.WithTimeout(ctx, limits.Timeout)
	defer cancel()
	stdout := &boundedOutput{maximum: limits.MaxBuffer, cancel: cancel}
	stderr := &boundedOutput{maximum: limits.MaxBuffer, cancel: cancel}
	env := []string{}
	for _, key := range n.Environment.Keys() {
		env = append(env, key+"="+get(n.Environment, key))
	}
	run, err := process.StartOwned(deadline, process.Spec{Path: command.File, Args: append([]string{}, command.Args...), Cwd: n.Cwd, Env: env}, nil, stdout, stderr)
	if err != nil {
		return app.Output{}, &app.Error{Code: "PROCESS_FAILED", Message: "Client process failed or exceeded its time/output limit.", Output: "\n"}
	}
	termination, err := run.Wait()
	out, outLimit := stdout.read()
	diagnostic, errLimit := stderr.read()
	if err != nil || deadline.Err() != nil || outLimit || errLimit || termination.ChildExit != 0 || !termination.ReadersJoined || !termination.InputJoined || !termination.OwnedTreeGone || termination.CleanupError != nil {
		return app.Output{}, &app.Error{Code: "PROCESS_FAILED", Message: "Client process failed or exceeded its time/output limit.", Output: clip(Redact(out+"\n"+diagnostic), limits.MaxBuffer)}
	}
	return app.Output{Stdout: Redact(out), Stderr: Redact(diagnostic)}, nil
}
func clip(value string, maximum int) string {
	units := text16.Units(value)
	if len(units) > maximum {
		units = units[:maximum]
	}
	return text16.FromUnits(units)
}

var redactRules = []struct {
	pattern     *regexp.Regexp
	replacement string
}{
	{regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]"), ""},
	{regexp.MustCompile(`(?s)-----BEGIN [^-]*PRIVATE KEY-----.*?(?:-----END [^-]*PRIVATE KEY-----|$)`), "[REDACTED PRIVATE KEY]"},
	{regexp.MustCompile(`\b(?:sk-[a-zA-Z0-9_-]{8,}|gh[pousr]_[a-zA-Z0-9_]+|github_pat_[a-zA-Z0-9_]+|npm_[a-zA-Z0-9]+)\b`), "[REDACTED]"},
	{regexp.MustCompile(`(?i)(https?://)[^\s/@]+(?::[^\s/@]*)?@`), "${1}[REDACTED]@"},
	{regexp.MustCompile(`(?i)(\b(?:authorization|proxy-authorization|cookie|set-cookie)\s*["']?\s*[:=]\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\r\n,;}]+)`), "${1}[REDACTED]"},
	{regexp.MustCompile(`(?i)((?:[?&]|\b)[\w-]*(?:api[_-]?key|token|secret|password|passwd|_auth)[\w-]*["']?\s*[:=]\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s,"';&}]+)`), "${1}[REDACTED]"},
	{regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+[a-z\d+/_=.-]{8,}`), "[REDACTED]"},
	{regexp.MustCompile(`(?i)\beyJ[a-z\d_-]+\.[a-z\d_-]+\.[a-z\d_-]+\b`), "[REDACTED]"},
	{regexp.MustCompile("[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]"), ""},
}

func Redact(value string) string {
	for _, rule := range redactRules {
		value = rule.pattern.ReplaceAllString(value, rule.replacement)
	}
	return value
}
func (n *Native) String() string {
	return fmt.Sprintf("native client inventory (%s)", strings.TrimSpace(n.Platform))
}
