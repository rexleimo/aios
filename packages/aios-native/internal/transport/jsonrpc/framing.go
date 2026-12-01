package jsonrpc

import (
	"bufio"
	"io"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// EachLine assembles unbounded CR/LF/CRLF frames before Node-compatible UTF-8
// decoding and ECMAScript outside-whitespace trimming. It includes a nonempty
// final unterminated frame and returns consumer/read errors without owning input.
func EachLine(input io.Reader, consume func([]byte) error) error {
	reader := bufio.NewReader(input)
	var line []byte
	afterCR := false
	emit := func() error {
		decoded := text16.TrimSpace(text16.DecodeUTF8(line))
		line = nil
		if len(decoded) != 0 {
			return consume([]byte(decoded))
		}
		return nil
	}
	for {
		b, err := reader.ReadByte()
		if err != nil {
			if len(line) != 0 {
				if consumeErr := emit(); consumeErr != nil {
					return consumeErr
				}
			}
			if err == io.EOF {
				return nil
			}
			return err
		}
		if afterCR {
			afterCR = false
			if b == '\n' {
				continue
			}
		}
		if b == '\r' || b == '\n' {
			afterCR = b == '\r'
			if err := emit(); err != nil {
				return err
			}
		} else {
			line = append(line, b)
		}
	}
}
