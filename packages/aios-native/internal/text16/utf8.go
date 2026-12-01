package text16

import "golang.org/x/text/encoding/unicode"

// DecodeUTF8 matches Node Buffer.toString("utf8") for plain file bytes. It must
// not interpret raw WTF-8 bytes as escaped JavaScript surrogate code units.
func DecodeUTF8(data []byte) string {
	decoded, _ := unicode.UTF8.NewDecoder().Bytes(data)
	return string(decoded)
}
