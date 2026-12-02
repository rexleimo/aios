package jsonrpc

import (
	"bufio"
	"io"
	"strings"
	"unicode"

	xunicode "golang.org/x/text/encoding/unicode"
)

func isFrameSpace(r rune) bool {
	return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff'
}

// EachLine assembles unbounded CR/LF/CRLF frames before UTF-8 decoding and
// frame outside-whitespace trimming. It includes a nonempty final unterminated
// frame and returns consumer/read errors without owning input.
func EachLine(input io.Reader, consume func([]byte) error) error {
	reader := bufio.NewReader(input)
	var line []byte
	afterCR := false
	emit := func() error {
		raw, _ := xunicode.UTF8.NewDecoder().Bytes(line)
		decoded := strings.TrimFunc(string(raw), isFrameSpace)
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
