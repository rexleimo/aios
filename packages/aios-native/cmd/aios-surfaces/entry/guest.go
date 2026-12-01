package entry

import (
	"context"
	"encoding/json"
	"os"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/guests"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	guest "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type ExternalHookRequest struct {
	Owner         string      `json:"owner"`
	Source        *v.Value    `json:"source"`
	Hook          string      `json:"hook"`
	Arguments     guest.Graph `json:"arguments"`
	LoadTimeoutMS *int        `json:"loadTimeoutMs"`
}
type ExternalHookConfig struct {
	Interpreter string
	Environment []string
	Cwd         string
}

func InvokeExternalHook(ctx context.Context, request ExternalHookRequest, config ExternalHookConfig) (guest.Result, error) {
	program := ""
	if request.Source != nil && request.Source.Kind == v.String {
		program = request.Source.Text
	}
	if text16.TrimSpace(program) == "" {
		return (guest.Host{}).Invoke(ctx, guest.Request{})
	}
	source, err := guest.AdmitExternal(request.Owner, program)
	if err != nil {
		return guest.Result{}, err
	}
	invocation := guest.Request{Source: source, Hook: request.Hook, Arguments: request.Arguments, LoadTimeoutMS: request.LoadTimeoutMS}
	host := guest.Host{}
	runtime, err := adapter.OpenRuntime(config.Interpreter, config.Environment, config.Cwd)
	if err != nil {
		return guest.Result{}, err
	}
	host.Interpreter = runtime.Interpreter
	result, err := host.Invoke(ctx, invocation)
	if result.Lifecycle.OwnedTreeGone || result.Lifecycle.State == "" {
		if cleanupErr := runtime.Close(); err == nil {
			err = cleanupErr
		}
	}
	return result, err
}
func invokeGuestSDK(ctx context.Context, raw []byte) (*v.Value, error) {
	var request ExternalHookRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	result, err := InvokeExternalHook(ctx, request, ExternalHookConfig{Interpreter: os.Getenv("AIOS_EXTERNAL_GUEST_RUNTIME"), Environment: os.Environ(), Cwd: cwd})
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return v.Parse(encoded)
}
