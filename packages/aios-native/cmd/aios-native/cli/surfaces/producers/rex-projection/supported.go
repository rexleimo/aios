package rexprojection

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// Fixed transport adapter imports only the independent product's public entry.
// This export has no invented JSON API operation and no AIOS Node dependency.
const supportedBootstrap = `import {pathToFileURL} from 'node:url';
if(Number(process.versions.node.split('.')[0])!==24)throw Error('independent Rex requires Node >=24 <25');
const rex=await import(pathToFileURL(process.argv[1]).href);
if(typeof rex.supportedClients!=='function'||typeof rex.installClientProjection!=='function')throw Error('required independent public Rex projection API unavailable');
process.stdout.write(JSON.stringify(rex.supportedClients())+'\n');`

func (r Runtime) supported(ctx context.Context, workspace string, timeout time.Duration) ([]string, error) {
	if err := r.authenticate(ctx); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out bytes.Buffer
	child, err := native.StartOwned(ctx, native.Spec{Path: r.Executable, Args: []string{"--input-type=module", "--eval", supportedBootstrap, "--", filepath.Join(r.PackageRoot, "src/index.mjs")}, Cwd: workspace}, nil, &out, nil)
	if err != nil {
		return nil, err
	}
	result, waitErr := child.Wait()
	closeErr := child.Close()
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if waitErr != nil || closeErr != nil || result.ChildExit != 0 || !result.InputJoined || !result.ReadersJoined || !result.OwnedTreeGone || result.CleanupError != nil {
		return nil, fmt.Errorf("independent Rex supportedClients did not finish cleanly")
	}
	var supported []string
	if err = json.Unmarshal(out.Bytes(), &supported); err != nil {
		return nil, fmt.Errorf("independent Rex supportedClients returned invalid JSON: %w", err)
	}
	seen := map[string]bool{}
	for _, client := range supported {
		if client == "" || seen[client] {
			return nil, fmt.Errorf("independent Rex supportedClients returned invalid client data")
		}
		seen[client] = true
	}
	return supported, nil
}
