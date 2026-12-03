//go:build !windows && !linux && !darwin

package identity

import "errors"

type Observation struct {
	Exists   bool
	Creation string
	State    string
}

func Probe(int) (Observation, error) {
	return Observation{}, errors.New("runtime process identity observation is not implemented on this test host")
}
