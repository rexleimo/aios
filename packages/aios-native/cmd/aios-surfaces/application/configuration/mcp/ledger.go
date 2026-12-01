package mcp

import (
	"fmt"
	"regexp"
	"strings"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Ledger struct {
	Client   string
	Entries  *v.Value
	Original c.Snapshot
	Corrupt  string
	Missing  bool
}

func DecodeLedger(client string, snapshot c.Snapshot) Ledger {
	result := Ledger{Client: client, Entries: v.NewObject(), Original: snapshot, Missing: !snapshot.Exists}
	if !snapshot.Exists {
		return result
	}
	parsed, err := v.Parse([]byte(strings.TrimPrefix(text16.DecodeUTF8(snapshot.Raw), "\ufeff")))
	if err != nil {
		result.Corrupt = "unparsable: " + err.Error()
		return result
	}
	if parsed.Kind != v.Object || parsed.Get("schemaVersion") == nil || parsed.Get("schemaVersion").Numeric != 1 {
		result.Corrupt = "schema-version-mismatch"
		return result
	}
	entries := parsed.Get("entries")
	if entries == nil || entries.Kind != v.Object {
		result.Corrupt = "invalid-entries"
		return result
	}
	for _, member := range entries.Members {
		if !validRecord(member.Value) {
			result.Corrupt = "invalid-ownership-record"
			return result
		}
	}
	result.Entries = entries
	return result
}

var fingerprintPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func validRecord(record *v.Value) bool {
	if record == nil || record.Kind != v.Object || record.Get("fingerprint") == nil || record.Get("fingerprint").Kind != v.String || !fingerprintPattern.MatchString(text(record, "fingerprint")) {
		return false
	}
	for _, key := range []string{"scope", "serverName", "configPath", "entryPath", "format", "note"} {
		if value := record.Get(key); value != nil && value.Kind != v.String {
			return false
		}
	}
	if origin := record.Get("origin"); origin != nil && (origin.Kind != v.String || origin.Text != "aios" && origin.Text != "adopted") {
		return false
	}
	for _, key := range []string{"createdAt", "lastVerifiedAt"} {
		if value := record.Get(key); value != nil && value.Kind != v.Null && value.Kind != v.String {
			return false
		}
	}
	if value := record.Get("bucketCreated"); value != nil && value.Kind != v.Boolean {
		return false
	}
	if value := record.Get("rootKeysCreated"); value != nil {
		if value.Kind != v.Array {
			return false
		}
		for _, key := range value.Items {
			if key == nil || key.Kind != v.String {
				return false
			}
		}
	}
	if value := record.Get("rootKeyValues"); value != nil && value.Kind != v.Object {
		return false
	}
	return true
}
func (ledger Ledger) Encode() ([]byte, error) {
	if ledger.Corrupt != "" {
		return nil, fmt.Errorf("MCP_LEDGER_INVALID")
	}
	raw, err := obj(field("schemaVersion", v.NewNumber(1)), field("clientId", str(ledger.Client)), field("entries", ledger.Entries)).Encode("  ", false)
	return append(raw, '\n'), err
}
