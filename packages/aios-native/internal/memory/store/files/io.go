// Package files owns Memo's file mechanisms, without event or governance policy.
package files

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func Exists(file string) bool { _, err := os.Stat(file); return err == nil }
func ReadText(file string) (string, error) {
	raw, err := ReadRequired(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return raw, err
}
func ReadRequired(file string) (string, error) {
	raw, err := os.ReadFile(file)
	return text16.DecodeUTF8(raw), fileError(err, file, "read")
}
func EnsureParent(file string) error {
	dir := filepath.Dir(file)
	return fileError(os.MkdirAll(dir, 0755), dir, "mkdir")
}
func WriteText(file, content string) error {
	if err := EnsureParent(file); err != nil {
		return err
	}
	return fileError(os.WriteFile(file, []byte(text16.UTF8(content)), 0644), file, "write")
}
func AppendText(file, content string) error {
	if err := EnsureParent(file); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fileError(err, file, "append")
	}
	_, err = f.WriteString(text16.UTF8(content))
	closed := f.Close()
	if err != nil {
		return fileError(err, file, "append")
	}
	return fileError(closed, file, "append")
}
func AtomicText(file, content string) error {
	if err := EnsureParent(file); err != nil {
		return err
	}
	// Frozen atomicTempPath: sanitized target basename, actual PID and UUIDv4.
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	random[6], random[8] = random[6]&0x0f|0x40, random[8]&0x3f|0x80
	id := fmt.Sprintf("%x-%x-%x-%x-%x", random[:4], random[4:6], random[6:8], random[8:10], random[10:])
	base := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("<>:\"/\\|?*", r) {
			return '-'
		}
		return r
	}, filepath.Base(file))
	temporary := filepath.Join(filepath.Dir(file), fmt.Sprintf(".%s.%d.%s.tmp", base, os.Getpid(), id))
	f, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return fileError(err, temporary, "write")
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(text16.UTF8(content))
	closed := f.Close()
	if err != nil {
		return err
	}
	if closed != nil {
		return closed
	}
	return renameError(os.Rename(f.Name(), file), f.Name(), file)
}
func SHA256(text string) string {
	return SHA256Bytes([]byte(text16.UTF8(text)))
}
func SHA256Bytes(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

type Part struct{ RelativePath, Content string }

type BinaryPart struct {
	RelativePath string
	Content      []byte
}

func HashParts(parts []Part) string {
	raw := make([]BinaryPart, len(parts))
	for index, part := range parts {
		raw[index] = BinaryPart{part.RelativePath, []byte(text16.UTF8(part.Content))}
	}
	return HashBinaryParts(raw)
}
func HashBinaryParts(parts []BinaryPart) string {
	h := sha256.New()
	for _, part := range parts {
		h.Write([]byte(text16.UTF8(part.RelativePath)))
		h.Write([]byte{0})
		h.Write(part.Content)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ResolvePath follows lexical Node resolution, including final spaces on Windows.
func ResolvePath(raw string) (string, error) {
	resolved, err := filepath.Abs(filepath.Join(raw, ".aios-path-resolution"))
	if err != nil {
		return "", err
	}
	return filepath.Dir(resolved), nil
}
