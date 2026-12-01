// Package embedding provides a minimal compatibility entrypoint for the
// deprecated `debug-hub-api` subcommand in cmd/aios-native/commands.go.
package embedding

import (
	"context"
	"errors"
	"fmt"
	"io"

	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func Run(_ context.Context, args []string, _ io.ReadCloser, output io.Writer) error {
	if len(args) > 0 && args[0] == "describe" {
		payload := d.O(
			d.F("schemaVersion", d.N(1)),
			d.F("backend", d.S("go")),
			d.F("serverInfo", app.ServerInfo()),
			d.F("capabilities", app.Capabilities()),
			d.F("tools", app.Tools()),
		)
		b, err := j.Stringify(payload, 0)
		if err != nil {
			return err
		}
		_, err = output.Write(append(b, '\n'))
		return err
	}
	if len(args) == 0 {
		return errors.New("debug-hub-api RPC bridge has been removed; use 'aios-native debug-hub' directly")
	}
	return fmt.Errorf("debug-hub-api mode %q has been removed; use 'aios-native debug-hub' directly", args[0])
}
