package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"sync"
	"sync/atomic"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/jsonrpc"
)

// Retain the relay's internal seam while shared jsonrpc owns frame decoding.
var eachLine = jsonrpc.EachLine

type lineWriter struct {
	mu      sync.Mutex
	writer  io.Writer
	stopped atomic.Bool
}

func (w *lineWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped.Load() {
		return 0, io.ErrClosedPipe
	}
	n, err := w.writer.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	return n, err
}

func (w *lineWriter) line(data []byte) error {
	// JSON callbacks may pretty-print; compact whitespace outside strings only.
	if bytes.ContainsAny(data, "\r\n") {
		var compact bytes.Buffer
		if err := json.Compact(&compact, data); err != nil {
			return err
		}
		data = compact.Bytes()
	}
	_, err := w.Write(append(data, '\n'))
	return err
}
