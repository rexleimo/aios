// verify-runner retains release verification owners across separate tool calls.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func main() {
	if process.Worker() {
		return
	}
	if err := serve(); err != nil {
		_ = json.NewEncoder(os.Stderr).Encode(map[string]string{"event": "verification-host-failed", "error": err.Error()})
		os.Exit(1)
	}
}

func serve() error {
	directory := flag.String("directory", "", "Private directory for verification evidence")
	ready := flag.String("ready", "", "Exclusive private ready file")
	flag.Parse()
	if !filepath.IsAbs(*directory) || !filepath.IsAbs(*ready) {
		return errors.New("directory and ready file must be absolute")
	}
	if err := os.MkdirAll(*directory, 0700); err != nil {
		return err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host := newHost(*directory, hex.EncodeToString(secret[:]))
	server := &http.Server{Handler: host, ReadHeaderTimeout: headerTimeout}
	host.server = server
	file, err := os.OpenFile(*ready, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(file).Encode(map[string]string{"endpoint": "http://" + listener.Addr().String(), "token": host.token})
	err = errors.Join(err, file.Sync(), file.Close())
	if err != nil {
		return fmt.Errorf("publish ready file: %w", err)
	}
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		<-host.stopped
		return host.shutdownError
	}
	return err
}
