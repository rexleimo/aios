//go:build ignore

// Synthetic argv/status fixture only. This is never native Auth acceptance.
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	_ = json.NewEncoder(os.Stdout).Encode(os.Args[1:])
	fmt.Fprintln(os.Stderr, "synthetic-forwarder-stderr")
	os.Exit(17)
}
