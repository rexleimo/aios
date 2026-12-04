//go:build !windows && !linux && !darwin

package fsidentity

import "fmt"

func Read(path string) (map[string]string, error) {
	return nil, fmt.Errorf("workflow surface identity is unavailable on this platform")
}
