//go:build !windows && !darwin

package proxy

func system() map[string]string { return map[string]string{} }
