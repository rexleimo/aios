package clients

import (
	_ "embed"
	"encoding/json"
)

//go:embed definitions.json
var declaration []byte

type Definition struct {
	ID      string   `json:"id"`
	Command string   `json:"command"`
	Aliases []string `json:"aliases"`
}

func Definitions() ([]Definition, error) {
	var value struct {
		Definitions []Definition `json:"definitions"`
	}
	if err := json.Unmarshal(declaration, &value); err != nil {
		return nil, err
	}
	return value.Definitions, nil
}
