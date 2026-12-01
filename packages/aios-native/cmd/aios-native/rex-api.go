package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
)

// runRexAPI is the native host's public transport probe. It emits the canonical
// result only; the independently installed Rex product retains all policy.
func runRexAPI(ctx context.Context, args []string, input io.ReadCloser, output io.Writer) error {
	flags := flag.NewFlagSet("rex-api", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	cwd, err := os.Getwd()
	if err != nil {
		return errors.New("cannot resolve native workspace")
	}
	root := flags.String("root", cwd, "Rex workspace")
	executable := flags.String("executable", "", "external Rex executable")
	entry := flags.String("entry", "", "external Rex CLI script, when using Node")
	operation := flags.String("operation", "", "explicit Rex public operation")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *operation == "" {
		return errors.New("usage: aios-native rex-api --operation <operation> [--executable <rex-binary-or-interpreter>] [--root <workspace>] [--entry <rex-cli-script>]")
	}
	execPath, entryPath := *executable, *entry
	if execPath == "" {
		rexRoot := rex.ResolveRoot("", *root)
		if !rex.HasPublicAPI(rexRoot) {
			return errors.New("usage: aios-native rex-api --operation <operation> --executable <rex-binary-or-interpreter> [--root <workspace>] [--entry <rex-cli-script>]")
		}
		node, err := exec.LookPath("node")
		if err != nil {
			return errors.New("independent Rex Node runtime unavailable")
		}
		execPath = node
		if entryPath == "" {
			entryPath = filepath.Join(rexRoot, "rex-harness", "bin", "rex-harness.mjs")
		}
	}
	var prefix []string
	if entryPath != "" {
		prefix = []string{entryPath}
	}
	client, err := rex.NewClient(rex.Config{Executable: execPath, Args: prefix, Root: *root})
	if err != nil {
		return err
	}
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = input.Close()
		case <-finished:
		}
	}()
	defer close(finished)
	params, err := io.ReadAll(io.LimitReader(input, rex.InputLimit+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errors.New("cannot read Rex operation parameters")
	}
	if len(params) > rex.InputLimit {
		return errors.New("Rex parameters exceed the input limit")
	}
	if len(bytes.TrimSpace(params)) == 0 {
		params = []byte("{}")
	}
	result, err := client.Call(ctx, *operation, json.RawMessage(params))
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(result)
}
