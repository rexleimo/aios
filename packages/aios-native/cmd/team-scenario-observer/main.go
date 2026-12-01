package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario/observer"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"
)

func run() error {
	if len(os.Args) != 3 {
		return errors.New("usage: team-scenario-observer SETUP READY")
	}
	setup, err := scenario.Load(os.Args[1])
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second}
	host := observer.New(setup)
	host.Stop = func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(closeCtx)
	}
	server.Handler = host
	ready, err := json.Marshal(map[string]any{"endpoint": "http://" + listener.Addr().String(), "pid": os.Getpid()})
	if err != nil {
		return err
	}
	if err = os.WriteFile(os.Args[2], ready, 0600); err != nil {
		listener.Close()
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(closeCtx)
	}()
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
