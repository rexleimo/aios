package scenario

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

func Digest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func Load(file string) (Setup, error) {
	var setup Setup
	raw, err := os.ReadFile(file)
	if err != nil {
		return setup, err
	}
	err = text16.Unmarshal(raw, &setup)
	if err != nil {
		return setup, err
	}
	if setup.Kind != "owned-team-harness-synthetic-setup" || setup.Network || setup.RealClients || setup.Handle == "" || setup.Workspace == "" || setup.Installation == "" {
		return setup, errors.New("explicit owned finite setup required")
	}
	return setup, nil
}

func Original(request Request, fixture PreparedCase) ([]byte, error) {
	raw, err := os.ReadFile(fixture.RequestPath)
	if err != nil {
		return nil, err
	}
	if Digest(raw) != fixture.RequestSHA256 {
		return nil, errors.New("original request source hash changed")
	}
	var original, actual map[string]any
	if err = text16.Unmarshal(raw, &original); err != nil {
		return nil, err
	}
	encoded, err := text16.Marshal(request)
	if err != nil {
		return nil, err
	}
	if err = text16.Unmarshal(encoded, &actual); err != nil {
		return nil, err
	}
	delete(actual, "setupHandle")
	delete(original, "setupHandle")
	// Absent callbacks and its empty slice are equivalent only at the transport
	// decoder; every original operation/input/scenario field must remain exact.
	if value, ok := actual["callbacks"]; ok && value == nil {
		delete(actual, "callbacks")
	}
	if !reflect.DeepEqual(actual, original) {
		return nil, errors.New("fixture does not match unchanged original request")
	}
	return raw, nil
}

func observerCall(ctx context.Context, setup Setup, route string, body any) error {
	u, err := url.Parse(setup.ObserverURL)
	if err != nil {
		return err
	}
	if u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") {
		return errors.New("independent observer must be an explicit loopback host")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(setup.ObserverURL, "/")+route, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+setup.ObserverToken)
	req.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		diagnostic, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("independent observer refused %s: %s", route, diagnostic)
	}
	return nil
}

// Serve preserves the ordinary SDK ABI. A scenario envelope requires both the
// original explicit setupHandle and separately configured owned fixture setup.
func Serve(ctx context.Context, input io.Reader, output io.Writer, b Bindings) error {
	decoder := json.NewDecoder(input)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return err
	}
	var request Request
	if err := text16.Unmarshal(raw, &request); err != nil {
		return err
	}
	if request.ScenarioID == "" || request.SetupHandle == "" {
		if b.Direct == nil {
			return errors.New("actual SDK entry unavailable")
		}
		return b.Direct(ctx, io.MultiReader(bytes.NewReader(raw), decoder.Buffered(), input), output)
	}
	setup, err := Load(os.Getenv("AIOS_TEAM_SCENARIO_SETUP"))
	if err != nil {
		return err
	}
	if request.SchemaVersion != 1 || request.SetupHandle != setup.Handle || filepath.Base(request.ScenarioID) != request.ScenarioID {
		return errors.New("invalid explicit scenario identity or setup handle")
	}
	fixture, ok := setup.Cases[request.ScenarioID]
	if !ok {
		return errors.New("original scenario absent from owned fixture setup")
	}
	original, err := Original(request, fixture)
	if err != nil {
		return err
	}
	if len(request.Callbacks) > 0 {
		return errors.New("original finite callback relay must be bound before scenario envelope execution")
	}
	if err = observerCall(ctx, setup, "/prepare", map[string]any{"scenarioId": request.ScenarioID, "op": request.Op}); err != nil {
		return err
	}
	value, err := b.Execute(ctx, request, fixture, setup)
	if err != nil {
		return err
	}
	result, err := text16.Marshal(value)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(setup.Workspace, "raw"), 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Join(setup.Workspace, "raw"), request.ScenarioID+"-")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "request.raw"), original, 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "value.json"), result, 0600); err != nil {
		return err
	}
	if err = observerCall(ctx, setup, "/observe", map[string]any{"scenarioId": request.ScenarioID, "op": request.Op, "directory": dir, "valueSHA256": Digest(result)}); err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(struct {
		SchemaVersion int             `json:"schemaVersion"`
		ScenarioID    string          `json:"scenarioId"`
		Value         json.RawMessage `json:"value"`
	}{1, request.ScenarioID, result})
}
