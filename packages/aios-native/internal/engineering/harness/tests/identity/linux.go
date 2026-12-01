//go:build linux

package identity

import (
	"fmt"
	"os"
	"strings"
)

type Observation struct {
	Exists   bool
	Creation string
	State    string
}

func Probe(pid int) (Observation, error) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if os.IsNotExist(err) {
		return Observation{}, nil
	}
	if err != nil {
		return Observation{}, err
	}
	last := strings.LastIndexByte(string(raw), ')')
	if last < 0 {
		return Observation{}, fmt.Errorf("unknown proc identity")
	}
	fields := strings.Fields(string(raw[last+1:]))
	if len(fields) < 20 {
		return Observation{}, fmt.Errorf("incomplete proc identity")
	}
	return Observation{true, fields[19], fields[0]}, nil
}
