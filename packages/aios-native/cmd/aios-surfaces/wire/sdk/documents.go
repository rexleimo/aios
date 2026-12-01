// Package sdk contains closed, named source-compatibility bindings. No module
// name, arbitrary export resolver, or AIOS JavaScript evaluator is accepted.
package sdk

import (
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats"
	jsondocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/json"
	tomldocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/toml"
	yamldocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/yaml"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type DocumentRequest struct {
	Format  string        `json:"format"`
	Profile string        `json:"profile"`
	Action  string        `json:"action"`
	Raw     string        `json:"raw"`
	Path    []string      `json:"path"`
	Name    string        `json:"name"`
	Entry   *values.Value `json:"entry"`
}

func EditDocument(request DocumentRequest) (*values.Value, error) {
	var family formats.Family
	switch request.Format {
	case "json":
		family = jsondocument.Document{}
	case "toml":
		family = tomldocument.Document{}
	case "yaml":
		family = yamldocument.Document{Profile: request.Profile}
	default:
		return nil, fmt.Errorf("landing-format-not-wired:%s", request.Format)
	}
	if request.Action == "read" {
		read, err := family.Read(request.Raw, request.Path)
		if err != nil {
			return nil, err
		}
		return values.NewObject(values.Field("found", values.NewBool(read.Found)), values.Field("entries", read.Entries)), nil
	}
	var result formats.EditResult
	var err error
	switch request.Action {
	case "insert":
		result, err = family.Insert(request.Raw, request.Path, request.Name, request.Entry)
	case "replace":
		result, err = family.Replace(request.Raw, request.Path, request.Name, request.Entry)
	case "remove":
		result, err = family.Remove(request.Raw, request.Path, request.Name)
	default:
		return nil, fmt.Errorf("unknown configuration document operation: %s", request.Action)
	}
	if err != nil {
		return nil, err
	}
	response := values.NewObject(values.Field("text", values.NewString(result.Text)))
	if request.Action != "remove" {
		response.Set("replaced", values.NewBool(result.Replaced))
		if request.Format != "toml" && request.Action == "insert" || request.Format == "json" {
			response.Set("createdBucket", values.NewBool(result.CreatedBucket))
		}
		return response, nil
	}
	response.Set("changed", values.NewBool(result.Changed))
	if !result.Changed {
		response.Set("reason", values.NewString(result.Reason))
		return response, nil
	}
	response.Set("removedName", values.NewString(request.Name))
	if request.Format != "toml" {
		response.Set("residue", values.NewString(result.Residue))
	}
	return response, nil
}
