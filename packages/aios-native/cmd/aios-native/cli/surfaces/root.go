package surfaces

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

//go:embed root-help.txt
var rootHelp string

// Root handles only the inherited help/version grammar. Domain dispatch remains
// with its existing owners. The version is read from the selected installation.
func Root(args []string, install string, output io.Writer) (bool, error) {
	if len(args) != 1 {
		return false, nil
	}
	switch args[0] {
	case "--help", "-h":
		_, err := io.WriteString(output, rootHelp)
		return true, err
	case "--version", "-V", "version":
		if install == "" {
			return true, fmt.Errorf("native installation root unavailable for version")
		}
		raw, err := os.ReadFile(filepath.Join(install, "VERSION"))
		if err != nil {
			return true, err
		}
		_, err = fmt.Fprintf(output, "AIOS %s\n", text16.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff")))
		return true, err
	default:
		return false, nil
	}
}
