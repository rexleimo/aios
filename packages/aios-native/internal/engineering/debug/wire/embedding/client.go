package embedding

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

func argument(args []string, name string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == name {
			return args[i+1]
		}
	}
	return ""
}
func writeJSON(out io.Writer, v d.Value) error {
	b, e := j.Stringify(v, 0)
	if e != nil {
		return e
	}
	_, e = out.Write(append(b, '\n'))
	return e
}

// Run exposes one purpose-specific embedding endpoint. Its request subcommand
// only transports a frame to the already-owned peer; it executes no operations.
func Run(ctx context.Context, args []string, input io.ReadCloser, output io.Writer) error {
	if len(args) == 0 {
		return errors.New("Usage: aios-native debug-hub-api describe|serve|await-ready|request")
	}
	switch args[0] {
	case "describe":
		return writeJSON(output, d.O(d.F("schemaVersion", d.N(1)), d.F("backend", d.S("go")), d.F("serverInfo", d.O(d.F("name", d.S("debug-hub")), d.F("version", d.S("0.3.0")))), d.F("capabilities", d.O(d.F("tools", d.O()))), d.F("tools", app.Tools())))
	case "serve":
		token, file := argument(args, "--owner"), argument(args, "--rendezvous")
		if token == "" || file == "" || !filepath.IsAbs(file) {
			return errors.New("Debug embedding requires an owned absolute rendezvous and capability")
		}
		home, e := os.UserHomeDir()
		if e != nil {
			return e
		}
		if e = os.Chdir(home); e != nil {
			return e
		}
		return Serve(ctx, token, file, input)
	case "await-ready":
		token, file := argument(args, "--owner"), argument(args, "--rendezvous")
		deadline := time.NewTimer(10 * time.Second)
		defer deadline.Stop()
		tick := time.NewTicker(2 * time.Millisecond)
		defer tick.Stop()
		for {
			if b, e := os.ReadFile(file); e == nil {
				v, e := j.Parse(b)
				if e == nil && v.Get("token").Text == token {
					return writeJSON(output, v)
				}
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-deadline.C:
				return errors.New("Native Debug peer startup did not produce its owned rendezvous")
			case <-tick.C:
			}
		}
	case "request":
		file := argument(args, "--rendezvous")
		b, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		ready, e := j.Parse(b)
		if e != nil {
			return e
		}
		address := ready.Get("address").Text
		host, _, e := net.SplitHostPort(address)
		if e != nil || host != "127.0.0.1" {
			return errors.New("Invalid owned Debug peer endpoint")
		}
		request, e := io.ReadAll(input)
		if e != nil {
			return e
		}
		v, e := j.Parse(request)
		if e != nil {
			return e
		}
		if v.Get("token").Text != ready.Get("token").Text {
			return errors.New("Debug request capability mismatch")
		}
		conn, e := net.Dial("tcp4", address)
		if e != nil {
			return e
		}
		defer conn.Close()
		if _, e = conn.Write(append(request, '\n')); e != nil {
			return e
		}
		response, e := bufio.NewReader(conn).ReadBytes('\n')
		if e != nil {
			return e
		}
		_, e = output.Write(response)
		return e
	default:
		return fmt.Errorf("Unknown Debug embedding transport mode: %s", args[0])
	}
}
