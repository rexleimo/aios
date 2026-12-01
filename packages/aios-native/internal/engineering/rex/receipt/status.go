// Package receipt implements only independent Rex's fixed public CLI protocol.
package receipt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"os/exec"
	"path/filepath"
	"sync"
)

type Config struct{ Runtime, Entry, Root string }
type capture struct {
	mu sync.Mutex
	bytes.Buffer
	limit    int
	overflow bool
	cancel   context.CancelFunc
}

func (c *capture) Write(raw []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(raw)
	if len(raw) > c.limit-c.Len() {
		c.overflow = true
		c.cancel()
		raw = raw[:max(0, c.limit-c.Len())]
	}
	_, _ = c.Buffer.Write(raw)
	return n, nil
}
func Status(parent context.Context, config Config, key string) (json.RawMessage, bool, error) {
	if !filepath.IsAbs(config.Runtime) || !filepath.IsAbs(config.Entry) {
		return nil, false, fmt.Errorf("external Rex installation runtime and entry must be absolute")
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	out := &capture{limit: 16 * 1024 * 1024, cancel: cancel}
	diagnostic := &capture{limit: 64 * 1024, cancel: cancel}
	cmd, cleanup, err := process.Start(ctx, process.Spec{Path: config.Runtime, Args: []string{config.Entry, "status", "--root", config.Root, "--work-item", key, "--full"}, Cwd: config.Root}, out, diagnostic)
	if err != nil {
		return nil, false, err
	}
	defer cleanup()
	err = cmd.Wait()
	if out.overflow || diagnostic.overflow {
		return nil, false, fmt.Errorf("external Rex public status output exceeded limit")
	}
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if err == nil {
		var v map[string]json.RawMessage
		if json.Unmarshal(out.Bytes(), &v) != nil || string(v["schemaVersion"]) != "1" || string(v["kind"]) != `"rex.standalone.workflow-result.v1"` || len(v["workflow"]) == 0 {
			return nil, false, fmt.Errorf("external Rex public status protocol mismatch")
		}
		var workflow struct{ Kind, WorkItemKey string }
		if json.Unmarshal(v["workflow"], &workflow) != nil || workflow.Kind != "rex.software-workflow-activation.v1" || workflow.WorkItemKey != key {
			return nil, false, fmt.Errorf("external Rex public status workflow identity mismatch")
		}
		return append([]byte(nil), out.Bytes()...), true, nil
	}
	var exit *exec.ExitError
	if !asExit(err, &exit) || exit.ExitCode() != 1 || len(bytes.TrimSpace(out.Bytes())) != 0 {
		return nil, false, fmt.Errorf("external Rex public status failed")
	}
	var failure struct {
		Schema int    `json:"schemaVersion"`
		Kind   string `json:"kind"`
		Error  string `json:"error"`
	}
	decoder := json.NewDecoder(bytes.NewReader(diagnostic.Bytes()))
	if decoder.Decode(&failure) == nil && decoder.Decode(new(any)) == io.EOF && failure.Schema == 1 && failure.Kind == "rex.cli-error.v1" && failure.Error != "" {
		if failure.Error == "rex standalone workflow not found: "+key {
			return nil, false, nil
		}
		return nil, false, errors.New(failure.Error)
	}
	return nil, false, fmt.Errorf("external Rex public status rejected state")
}
func asExit(err error, out **exec.ExitError) bool {
	value, ok := err.(*exec.ExitError)
	if ok {
		*out = value
	}
	return ok
}
