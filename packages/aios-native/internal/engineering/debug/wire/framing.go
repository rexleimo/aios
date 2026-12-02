package wire

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

// Frames deliberately requires LF. EOF drops any partial final line. ReadBytes
// grows its buffer; the debug SDK has no application-level frame size ceiling.
func Frames(input io.Reader, frame func([]byte), onError func(error)) error {
	reader := bufio.NewReader(input)
	for {
		line, e := reader.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			line = line[:len(line)-1]
			line = bytes.TrimSuffix(line, []byte{'\r'})
			frame(bytes.ToValidUTF8(line, []byte("\uFFFD")))
		}
		if e != nil {
			if errors.Is(e, io.EOF) {
				return nil
			}
			if onError != nil {
				onError(e)
			}
			return e
		}
	}
}
