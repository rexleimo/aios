// Package registry owns native runtime-ID/provider/command-name identity.
// definitions.json is the hash-bound projection of the original Node registry.
// Invocation strategies and model execution are separate responsibilities.
package registry

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

//go:embed definitions.json
var source []byte

type definition struct {
	RuntimeID, Provider, CommandName string
	CommandAliases                   []string
	ModelRouting, ModelArgFlag       string
	ModelProtocols                   []string
}

var definitions = func() []definition {
	var rows []definition
	if err := json.Unmarshal(source, &rows); err != nil {
		panic(err)
	}
	return rows
}()

func RuntimeIDs() []string {
	result := make([]string, 0, len(definitions))
	for _, row := range definitions {
		result = append(result, row.RuntimeID)
	}
	return result
}

func RuntimeClientProviders() map[string]string {
	result := make(map[string]string, len(definitions))
	for _, row := range definitions {
		result[row.RuntimeID] = row.Provider
	}
	return result
}

func Provider(runtimeID string) (string, bool) {
	value := strings.ToLower(text16.TrimSpace(runtimeID))
	for _, row := range definitions {
		if row.RuntimeID == value {
			return row.Provider, true
		}
	}
	return "", false
}

func CommandName(provider string) (string, error) {
	value := strings.ToLower(text16.TrimSpace(provider))
	for _, row := range definitions {
		if row.Provider == value {
			return row.CommandName, nil
		}
	}
	return "", fmt.Errorf("unknown client provider: %s", provider)
}

func CommandNames(provider string) ([]string, error) {
	value := strings.ToLower(text16.TrimSpace(provider))
	for _, row := range definitions {
		if row.Provider == value {
			return append([]string{row.CommandName}, row.CommandAliases...), nil
		}
	}
	return nil, fmt.Errorf("unknown client provider: %s", provider)
}
