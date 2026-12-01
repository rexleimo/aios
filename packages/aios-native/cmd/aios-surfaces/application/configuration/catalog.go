package configuration

import (
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type DeclaredCatalog struct {
	landings []Landing
	targets  *values.Value
	drift    *values.Value
}

func NewCatalog(raw []byte) (*DeclaredCatalog, error) {
	var data struct {
		Landings []Landing     `json:"landings"`
		Targets  *values.Value `json:"targets"`
		Drift    *values.Value `json:"drift"`
	}
	if err := text16.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	return &DeclaredCatalog{landings: data.Landings, targets: data.Targets, drift: data.Drift}, nil
}
func (catalog *DeclaredCatalog) Drift() *values.Value { return catalog.drift.Clone() }
func (catalog *DeclaredCatalog) Resolve(client, scope string, targets *values.Value) (Landing, error) {
	for _, candidate := range catalog.landings {
		if candidate.ClientID != client || candidate.Scope != scope {
			continue
		}
		result := candidate
		if candidate.CreateIfMissing != nil {
			copy := *candidate.CreateIfMissing
			result.CreateIfMissing = &copy
		}
		result.AllowedFields = append([]string{}, candidate.AllowedFields...)
		result.RequiredFields = append([]string{}, candidate.RequiredFields...)
		result.UnverifiedFields = append([]string{}, candidate.UnverifiedFields...)
		result.RequiresRootKeys = append([]RootKey{}, candidate.RequiresRootKeys...)
		for i := range result.RequiresRootKeys {
			result.RequiresRootKeys[i].CreateWith = result.RequiresRootKeys[i].CreateWith.Clone()
		}
		if targets == nil {
			return result, nil
		}
		declaration := targets.Get(client)
		scopes := declaration.Get("scopes")
		var selected *values.Value
		if scopes != nil && scopes.Kind == values.Array {
			for _, row := range scopes.Items {
				if row.Get("scope").CoerceString() == scope {
					selected = row
					break
				}
			}
		}
		result.Registered = selected != nil
		create := scope == "project"
		result.Format = "json"
		if selected != nil {
			result.File = selected.Get("file").CoerceString()
			format := selected.Get("format")
			if !format.Truthy() {
				format = declaration.Get("format")
			}
			if format != nil {
				result.Format = format.CoerceString()
			}
			if value := selected.Get("createIfMissing"); value != nil {
				create = value.Truthy()
			}
		} else if client == "pi" {
			if scope == "home" {
				result.File = "mcp.json"
			} else {
				result.File = ".mcp.json"
			}
		} else {
			return Landing{}, fmt.Errorf("no landing file for %s/%s", client, scope)
		}
		if client == "pi" && scope == "home" {
			create = true
		}
		result.CreateIfMissing = &create
		return result, nil
	}
	return Landing{}, fmt.Errorf("unknown MCP landing: %s/%s", client, scope)
}
