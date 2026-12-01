package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates/zonerules/generate/resource"
)

func TestDeterministicPinnedOutputs(t *testing.T) {
	raw, err := os.ReadFile("../data/zoneinfo64.txt")
	if err != nil {
		t.Fatal(err)
	}
	model, err := resource.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile("../data/zoneinfo.zip")
	if err != nil {
		t.Fatal(err)
	}
	first, err := render(model, archive)
	if err != nil {
		t.Fatal(err)
	}
	second, err := render(model, archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || len(second) != 2 {
		t.Fatal("output inventory")
	}
	for name, value := range first {
		committed, err := os.ReadFile(filepath.Join("../data", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(value, second[name]) || !bytes.Equal(value, committed) {
			t.Fatal("nondeterministic/stale output", name)
		}
	}
	archive[0] ^= 1
	if _, err = render(model, archive); err == nil {
		t.Fatal("corrupt archive bypassed authentication")
	}
	raw[0] ^= 1
	if _, err = resource.Parse(raw); err == nil {
		t.Fatal("corrupt source bypassed authentication")
	}
}
