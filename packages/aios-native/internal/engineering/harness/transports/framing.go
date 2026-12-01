// Package transports implements the Pi RPC wire boundary and owned close barrier.
package transports

import (
	"bytes"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"sync"
)

type Framer struct {
	mu         sync.Mutex
	buffer     []byte
	Record     func(map[string]any)
	ParseError func([]byte, error)
}

func (f *Framer) line(raw []byte) {
	raw = bytes.TrimSuffix(raw, []byte{'\r'})
	if len(raw) == 0 {
		return
	}
	var obj map[string]any
	if err := text16.Unmarshal(raw, &obj); err != nil {
		if f.ParseError != nil {
			f.ParseError(append([]byte{}, raw...), err)
		}
		return
	}
	if f.Record != nil {
		func() {
			defer func() {
				if problem := recover(); problem != nil {
					if f.ParseError != nil {
						f.ParseError(append([]byte{}, raw...), fmt.Errorf("%v", problem))
					}
				}
			}()
			f.Record(obj)
		}()
	}
}
func (f *Framer) Write(raw []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.buffer = append(f.buffer, raw...)
	for {
		n := bytes.IndexByte(f.buffer, '\n')
		if n < 0 {
			break
		}
		f.line(f.buffer[:n])
		f.buffer = f.buffer[n+1:]
	}
	return len(raw), nil
}
func (f *Framer) Flush() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.buffer) > 0 {
		f.line(f.buffer)
		f.buffer = nil
	}
}
