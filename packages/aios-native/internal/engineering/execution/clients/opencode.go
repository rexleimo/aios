package clients

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
)

type GenerationCache struct {
	mu     sync.Mutex
	values map[string]int
}

func normalizeGeneration(value string) int {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "v1", "1.x":
		return 1
	case "2", "v2", "2.x":
		return 2
	}
	return 0
}
func (c *GenerationCache) Detect(ctx context.Context, p ProcessPort, caller turn.LaunchContext) int {
	if override := normalizeGeneration(Env(caller.Env, "AIOS_OPENCODE_CLI_GENERATION")); override != 0 {
		return override
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil {
		c.values = map[string]int{}
	}
	if value, ok := c.values["opencode"]; ok {
		return value
	}
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result, err := p.Capture(probe, Invocation{Command: "opencode", Args: []string{"--version"}, Caller: caller})
	if result.Capture != nil {
		defer result.Capture.Close()
	}
	major := 0
	if err == nil {
		if match := regexp.MustCompile(`v?(\d+)\.\d+`).FindStringSubmatch(result.Output); match != nil {
			major, _ = strconv.Atoi(match[1])
		}
	}
	c.values["opencode"] = major
	return major
}
func StrictArgs(extra []string, env []string, major int) []string {
	if override := normalizeGeneration(Env(env, "AIOS_OPENCODE_CLI_GENERATION")); override != 0 {
		major = override
	}
	if major != 1 && major != 2 {
		major = 1
	}
	clean := []string{}
	for i, arg := range extra {
		if arg == "--agent" || strings.HasPrefix(arg, "--agent=") || i > 0 && extra[i-1] == "--agent" {
			continue
		}
		clean = append(clean, arg)
	}
	args := []string{"--agent", "aios-build"}
	if major == 1 && !turn.Bool(Env(env, "AIOS_OPENCODE_ENABLE_EXTERNAL_PLUGINS"), false) && !turn.Member("--pure", clean) {
		args = append(args, "--pure")
	}
	return append(args, clean...)
}
