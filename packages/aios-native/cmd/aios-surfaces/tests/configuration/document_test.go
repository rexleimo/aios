package configuration_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"testing"

	jsondocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/json"
	tomldocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/toml"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func decoded(t *testing.T, text string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func entry(t *testing.T, raw string) *values.Value {
	t.Helper()
	value, err := values.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// Golden bytes originate from frozen independentVectors K-JSON-ROUNDTRIP,
// K-TOML-ROUNDTRIP and K-MCP-CANONICAL. They are not produced by Go itself.
func TestOriginalJSONBytesRoundTrip(t *testing.T) {
	before := decoded(t, "ew0KICAiZm9yZWlnbiI6ICLwn5iAIiwNCiAgIm1jcFNlcnZlcnMiOiB7fQ0KfQ0K")
	expected := decoded(t, "ew0KICAiZm9yZWlnbiI6ICLwn5iAIiwNCiAgIm1jcFNlcnZlcnMiOiB7CiAgICAib3duZWQiOiB7CiAgICAgICJjb21tYW5kIjogImluZXJ0IgogICAgfQogIH0NCn0NCg==")
	document := jsondocument.Document{}
	inserted, err := document.Insert(before, []string{"mcpServers"}, "owned", entry(t, `{"command":"inert"}`))
	if err != nil {
		t.Fatal(err)
	}
	if inserted.Text != expected {
		t.Fatalf("inserted bytes mismatch\n%q\nwant %q", inserted.Text, expected)
	}
	removed, err := document.Remove(inserted.Text, []string{"mcpServers"}, "owned")
	if err != nil {
		t.Fatal(err)
	}
	if !removed.Changed || removed.Text != before || removed.Residue != "empty-bucket" {
		t.Fatalf("round-trip mismatch: %+v", removed)
	}
}
func TestOriginalTOMLBytesRoundTrip(t *testing.T) {
	before := decoded(t, "IyB1c2VyDQpbb3RoZXJdDQp4ID0gImEgYiINCg==")
	expected := decoded(t, "IyB1c2VyDQpbb3RoZXJdDQp4ID0gImEgYiINCg0KW21jcF9zZXJ2ZXJzLm93bmVkXQ0KY29tbWFuZCA9ICJpbmVydCINCmFyZ3MgPSBbImEgYiJdDQo=")
	document := tomldocument.Document{}
	inserted, err := document.Insert(before, []string{"mcp_servers"}, "owned", entry(t, `{"command":"inert","args":["a b"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if inserted.Text != expected {
		t.Fatalf("inserted TOML mismatch\n%q\nwant %q", inserted.Text, expected)
	}
	removed, err := document.Remove(inserted.Text, []string{"mcp_servers"}, "owned")
	if err != nil {
		t.Fatal(err)
	}
	if removed.Text != before {
		t.Fatalf("TOML round-trip mismatch %q", removed.Text)
	}
}
func TestSourceNumericKeyEnumeration(t *testing.T) {
	value := entry(t, `{"2":"two","10":"ten","lifecycle":"lazy","command":"inert","args":["x","y"]}`)
	encoded, err := value.Encode("", true)
	if err != nil {
		t.Fatal(err)
	}
	expected := `{"2":"two","10":"ten","args":["x","y"],"command":"inert","lifecycle":"lazy"}`
	if string(encoded) != expected {
		t.Fatalf("canonical bytes %q != %q", encoded, expected)
	}
	digest := sha256.Sum256(encoded)
	if hex.EncodeToString(digest[:]) != "f90d34b81fbd337d94f8c90434481e014e5e0230c94d26c65e86a0f85cd1da8c" {
		t.Fatal("fingerprint independent vector mismatch")
	}
}
func TestSourceDuplicateKeyFinalValueAndFirstPosition(t *testing.T) {
	value := entry(t, `{"z":1,"a":2,"z":3}`)
	encoded, err := value.Encode("", false)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"z":3,"a":2}` {
		t.Fatalf("duplicate property order %q", encoded)
	}
}
