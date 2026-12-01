package configuration_test

import (
	"errors"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/wire/sdk"
)

func TestYAMLAliasGraphPreserved(t *testing.T) {
	read, err := sdk.EditDocument(sdk.DocumentRequest{Format: "yaml", Profile: "yaml.lock.2.9.0", Action: "read", Raw: "mcp_servers:\n  loop: &loop {self: *loop}\n", Path: []string{"mcp_servers"}})
	if err != nil {
		t.Fatal(err)
	}
	loop := read.Get("entries").Get("loop")
	if loop.Get("self") != loop {
		t.Fatal("alias identity lost")
	}
	clone := loop.Clone()
	if clone == loop || clone.Get("self") != clone || !values.Equal(loop, clone) {
		t.Fatal("graph clone/equality lost alias")
	}
	clone.Set("foreign", values.NewBool(true))
	if values.Equal(loop, clone) {
		t.Fatal("cycle hid unequal member")
	}
	_, err = loop.Encode("", false)
	var fault *values.Fault
	if !errors.As(err, &fault) || fault.Name != "TypeError" || fault.Message != "Converting circular structure to JSON\n    --> starting at object with constructor 'Object'\n    --- property 'self' closes the circle" {
		t.Fatal("circular JSON did not preserve source error", err)
	}
}
