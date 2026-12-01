package configuration

import (
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Landing struct {
	Shape
	ClientID           string   `json:"clientId"`
	Scope              string   `json:"scope"`
	File               string   `json:"file"`
	RequiredFields     []string `json:"requiredFields"`
	UnknownFieldPolicy string   `json:"unknownFieldPolicy"`
	UnverifiedFields   []string `json:"unverifiedFields"`
	Writable           bool     `json:"writable"`
	Registered         bool     `json:"registered"`
	Note               string   `json:"note"`
}
type Catalog interface {
	Resolve(string, string, *values.Value) (Landing, error)
}
type EntryVerdict struct {
	OK                           bool
	Reason                       string
	UnknownFields, MissingFields []string
	Writable                     bool
	UnknownFieldPolicy           string
}

func AssertEntryAllowed(landing Landing, entry *values.Value) EntryVerdict {
	keys := entry.Keys()
	unknown, missing := []string{}, []string{}
	for _, key := range keys {
		if !contains(landing.AllowedFields, key) {
			unknown = append(unknown, key)
		}
	}
	for _, key := range landing.RequiredFields {
		if !contains(keys, key) {
			missing = append(missing, key)
		}
	}
	reason := "ok"
	if !landing.Writable {
		reason = "landing-not-writable"
	} else if len(missing) > 0 {
		reason = "required-field-missing"
	} else if len(unknown) > 0 {
		reason = "unknown-field"
	}
	return EntryVerdict{OK: len(unknown) == 0 && len(missing) == 0 && landing.Writable, Reason: reason, UnknownFields: unknown, MissingFields: missing, Writable: landing.Writable, UnknownFieldPolicy: landing.UnknownFieldPolicy}
}
func decodeSnapshot(snapshot Snapshot) string {
	if !snapshot.Exists {
		return ""
	}
	return text16.DecodeUTF8(snapshot.Raw)
}
func RequireLanding(catalog Catalog, client, scope string) (Landing, error) {
	if catalog == nil {
		return Landing{}, fmt.Errorf("MCP landing catalog unavailable")
	}
	return catalog.Resolve(client, scope, nil)
}
