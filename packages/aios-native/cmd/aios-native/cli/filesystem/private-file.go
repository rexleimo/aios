package filesystem

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	files "github.com/rexleimo/aios/packages/aios-native/internal/transport/filesystem"
)

func Run(ctx context.Context, args []string, input io.Reader, output io.Writer) error {
	if len(args) != 2 || args[0] != "create" || !filepath.IsAbs(args[1]) || ctx.Err() != nil {
		return errors.New("private-file: invalid request")
	}
	result, err := files.WriteExclusive(args[1], input)
	if err != nil {
		code := "EPRIVATEFILE"
		if errors.Is(err, os.ErrExist) {
			code = "EEXIST"
		}
		// 错误不包含路径、SID、输入内容或底层 reader 的任意错误文本。
		encodeErr := json.NewEncoder(output).Encode(map[string]any{"ok": false, "code": code})
		return errors.Join(errors.New("private-file: creation failed"), encodeErr)
	}
	return json.NewEncoder(output).Encode(result)
}
