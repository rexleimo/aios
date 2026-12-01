package entry

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/mcp"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/integrations"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/wire/cli"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/wire/sdk"
)

func RunSDK(ctx context.Context, input io.Reader, output io.Writer) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		var request struct {
			Operation string          `json:"operation"`
			Request   json.RawMessage `json:"request"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			return err
		}
		result, err := invokeSDK(ctx, request.Operation, request.Request)
		response := v.NewObject(v.Field("ok", v.NewBool(err == nil)))
		if err == nil {
			response.Set("value", result)
		} else {
			kind := "Error"
			if fault, ok := err.(*v.Fault); ok {
				kind = fault.Name
			}
			if _, ok := err.(*plugins.ManifestError); ok {
				kind = "PluginManifestError"
			}
			response.Set("name", v.NewString(kind))
			response.Set("error", v.NewString(err.Error()))
			if _, ok := err.(*cli.UsageError); ok {
				response.Set("usage", v.NewBool(true))
			}
		}
		raw, err := response.Encode("", false)
		if err != nil {
			return err
		}
		if _, err = output.Write(append(raw, '\n')); err != nil {
			return err
		}
	}
	return scanner.Err()
}
func invokeSDK(ctx context.Context, operation string, raw []byte) (*v.Value, error) {
	switch operation {
	case "plugin.guest":
		return invokeGuestSDK(ctx, raw)
	case "plugin.normalize":
		value, err := v.Parse(raw)
		if err != nil {
			return nil, err
		}
		return plugins.NormalizeManifest(value)
	case "plugin.registry":
		var request struct {
			Document             *v.Value
			Action, ID, Manifest string
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		var result *v.Value
		var err error
		if request.Action == "read" {
			result, err = plugins.RegistryView(request.Document)
		} else {
			result, err = plugins.ChangeRegistry(request.Document, request.Action, request.ID, request.Manifest)
		}
		if err != nil {
			return v.NewObject(v.Field("ok", v.NewBool(false)), v.Field("error", v.NewString(err.Error()))), nil
		}
		return v.NewObject(v.Field("ok", v.NewBool(true)), v.Field("value", result)), nil
	case "plugin.contributions":
		var request struct {
			Manifests  []plugins.Installed
			BaseViews  *v.Value
			EnabledIDs map[string]bool
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return plugins.Dispatch(plugins.DispatchRequest{Manifests: request.Manifests, BaseViews: request.BaseViews, EnabledIDs: request.EnabledIDs, ValidateIntegration: integrations.NormalizeEntry}), nil
	case "integrations.addConfig":
		var request integrations.ConfigRequest
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return NewIntegration().AddConfig(ctx, request)
	case "integrations.normalizeEntry":
		var request struct {
			ID    string
			Entry *v.Value
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return integrations.NormalizeEntry(request.ID, request.Entry)
	case "integrations.normalizeRegistry":
		request, err := v.Parse(raw)
		if err != nil {
			return nil, err
		}
		return integrations.NormalizeRegistry(request)
	case "integrations.fingerprint":
		request, err := v.Parse(raw)
		if err != nil {
			return nil, err
		}
		return v.NewString(string(integrations.Fingerprint(request))), nil
	case "integrations.classify":
		var request struct{ Actual, Desired, LedgerEntry *v.Value }
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return integrations.Classify(request.Actual, request.Desired, request.LedgerEntry), nil
	case "projections.apply":
		var request projections.Request
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return NewProjection().Apply(ctx, request)
	case "projections.render":
		var request struct {
			Previous          string
			Exists, Uninstall bool
			Operation         projections.Operation
			Repair            projections.Repair
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		result, err := projections.Render(request.Previous, request.Exists, request.Operation, request.Uninstall, request.Repair)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			return nil, err
		}
		return v.Parse(encoded)
	case "configuration.editDocument":
		var request sdk.DocumentRequest
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return sdk.EditDocument(request)
	case "mcp.parseArguments":
		var request []string
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		parsed, err := cli.ParseMCP(request)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(parsed)
		if err != nil {
			return nil, err
		}
		return v.Parse(encoded)
	case "mcp.normalizeEntry":
		var request struct {
			Client string   `json:"client"`
			Entry  *v.Value `json:"entry"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return mcp.Normalize(request.Client, request.Entry), nil
	case "mcp.fingerprint":
		value, err := v.Parse(raw)
		if err != nil {
			return nil, err
		}
		return v.NewString(mcp.Fingerprint(value)), nil
	case "mcp.classifyOwnership":
		var request struct{ Actual, Desired, LedgerEntry *v.Value }
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		return mcp.Classify(request.Actual, request.Desired, request.LedgerEntry), nil
	case "configuration.planServerEdits":
		port, err := NewConfigurationPort()
		if err != nil {
			return nil, err
		}
		result, err := port.PlanServerEdits(ctx, raw)
		if err != nil {
			return nil, err
		}
		return v.Parse(result)
	default:
		return nil, fmt.Errorf("unknown Surfaces SDK operation: %s", operation)
	}
}
