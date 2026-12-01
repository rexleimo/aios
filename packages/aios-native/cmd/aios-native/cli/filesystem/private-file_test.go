package filesystem

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type secretFailure struct{}

func (secretFailure) Read([]byte) (int, error) { return 0, errors.New("SECRET_reader_error") }

func TestPublicCreateAndSanitizedFailures(t *testing.T) {
	file := filepath.Join(t.TempDir(), "backup")
	var output bytes.Buffer
	if err := Run(context.Background(), []string{"create", file}, strings.NewReader("private"), &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), file) || !strings.Contains(output.String(), `"bytes":7`) {
		t.Fatal("unexpected success metadata")
	}
	output.Reset()
	if err := Run(context.Background(), []string{"create", file}, secretFailure{}, &output); err == nil || !strings.Contains(output.String(), "EEXIST") {
		t.Fatal("public collision failure missing")
	}
	for _, args := range [][]string{nil, {"create"}, {"create", "relative"}, {"invalid", file}, {"create", file, "extra"}, {"create", filepath.Join(t.TempDir(), "partial")}} {
		output.Reset()
		err := Run(context.Background(), args, secretFailure{}, &output)
		if err == nil || strings.Contains(err.Error()+output.String(), "SECRET_") {
			t.Fatal("failure leaked reader secret or succeeded")
		}
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "private" {
		t.Fatal("public refusal changed original")
	}
}
