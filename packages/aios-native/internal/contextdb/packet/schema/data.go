// Package schema owns ContextDB's source-compatible record projections. It has
// no Store, filesystem writer, client selector, or publication authority.
package schema

import (
	_ "embed"
	"encoding/json"
)

//go:embed source-data.json
var sourceData []byte

var canonicalData = func() struct {
	Agents            []string `json:"agents"`
	TriggerSeparators []rune   `json:"triggerSeparators"`
} {
	var data struct {
		Agents            []string `json:"agents"`
		TriggerSeparators []rune   `json:"triggerSeparators"`
	}
	if err := json.Unmarshal(sourceData, &data); err != nil {
		panic(err)
	}
	return data
}()

func validAgent(value string) bool {
	for _, agent := range canonicalData.Agents {
		if agent == value {
			return true
		}
	}
	return false
}
