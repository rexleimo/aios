package configuration

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type ProtocolError struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
	Status  int    `json:"status,omitempty"`
}

func (e *ProtocolError) Error() string { return e.Message }
func Failure(code, message string, status int) error {
	return &ProtocolError{Name: "Error", Code: code, Message: message, Status: status}
}
func ByteResponse(operation string, result *v.Value, err error) ([]byte, error) {
	if result == nil {
		result = v.NewObject()
	}
	result.Set("schema", v.NewString("aios.browser.configuration-"+operation+".response.v1"))
	if err != nil {
		failure := v.NewObject(v.Field("name", v.NewString("Error")), v.Field("message", v.NewString(err.Error())))
		var typed *ProtocolError
		if errors.As(err, &typed) {
			failure.Set("name", v.NewString(typed.Name))
			if typed.Code != "" {
				failure.Set("code", v.NewString(typed.Code))
			}
			if typed.Status != 0 {
				failure.Set("status", v.NewNumber(float64(typed.Status)))
			}
		}
		result.Set("error", failure)
	}
	raw, encodeErr := result.Encode("", false)
	if encodeErr != nil {
		return nil, errors.Join(err, encodeErr)
	}
	return raw, err
}
func ClosedRequest(raw []byte, operation string, keys ...string) (*v.Value, error) {
	request, err := v.Parse(raw)
	if err != nil {
		return nil, Failure("INVALID_REQUEST", err.Error(), 400)
	}
	if request.Kind != v.Object {
		return nil, Failure("INVALID_REQUEST", "request must be a JSON object", 400)
	}
	allowed := map[string]bool{"schema": true}
	for _, key := range keys {
		allowed[key] = true
		if request.Get(key) == nil {
			return nil, Failure("INVALID_REQUEST", "missing required field: "+key, 400)
		}
	}
	for _, key := range request.Keys() {
		if !allowed[key] {
			return nil, Failure("INVALID_REQUEST", "unknown field: "+key, 400)
		}
	}
	if schema := request.Get("schema"); schema != nil && (schema.Kind != v.String || schema.Text != "aios.browser.configuration-"+operation+".request.v1") {
		return nil, Failure("INVALID_REQUEST", "invalid request schema", 400)
	}
	return request, nil
}
func AbsoluteField(request *v.Value, key string) (string, error) {
	value := request.Get(key)
	if value == nil || value.Kind != v.String || !filepath.IsAbs(value.Text) {
		return "", Failure("INVALID_REQUEST", key+" must be an absolute platform path", 400)
	}
	return value.Text, nil
}
func StringMap(request *v.Value, key string) (map[string]string, error) {
	value := request.Get(key)
	if value == nil || value.Kind != v.Object {
		return nil, Failure("INVALID_REQUEST", key+" must be a string-to-string object", 400)
	}
	result := map[string]string{}
	for _, name := range value.Keys() {
		item := value.Get(name)
		if item.Kind != v.String {
			return nil, Failure("INVALID_REQUEST", fmt.Sprintf("%s.%s must be a string", key, name), 400)
		}
		result[name] = item.Text
	}
	return result, nil
}

type registryContextKey struct{}
type RegistrySession struct {
	File, LockPath string
	Active         atomic.Bool
}

func WithRegistrySession(ctx context.Context, session *RegistrySession) context.Context {
	return context.WithValue(ctx, registryContextKey{}, session)
}
func RegistrySessionFrom(ctx context.Context) *RegistrySession {
	session, _ := ctx.Value(registryContextKey{}).(*RegistrySession)
	return session
}
func CheckWriterContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if session := RegistrySessionFrom(ctx); session != nil && !session.Active.Load() {
		return Failure("REGISTRY_LOCK_RELEASED", "registry writer context has been released", 409)
	}
	return nil
}
