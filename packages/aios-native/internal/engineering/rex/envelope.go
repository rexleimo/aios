package rex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type request struct {
	SchemaVersion int             `json:"schemaVersion"`
	Operation     string          `json:"operation"`
	Params        json.RawMessage `json:"params"`
}

type response struct {
	SchemaVersion int             `json:"schemaVersion"`
	Kind          string          `json:"kind"`
	Operation     string          `json:"operation"`
	OK            *bool           `json:"ok"`
	Result        json.RawMessage `json:"result"`
	Error         *RemoteError    `json:"error"`
}

type RemoteError struct {
	// Fields retains only public name/message/code JSON, including lone UTF-16 units.
	Fields  json.RawMessage `json:"-"`
	Name    string          `json:"name"`
	Message string          `json:"message"`
	Code    json.RawMessage `json:"code,omitempty"`
}

func (e *RemoteError) Error() string {
	return fmt.Sprintf("Rex %s: %s", e.Name, e.Message)
}

func encodeRequest(operation string, params any) ([]byte, error) {
	if params == nil {
		params = map[string]any{}
	}
	data, err := json.Marshal(params)
	if err != nil {
		return nil, errors.New("Rex parameters cannot be encoded as JSON")
	}
	if len(data) == 0 || data[0] != '{' {
		return nil, errors.New("Rex parameters must be a JSON object")
	}
	input, err := json.Marshal(request{SchemaVersion: 1, Operation: operation, Params: data})
	if err != nil {
		return nil, errors.New("Rex request cannot be encoded as JSON")
	}
	if len(input) > InputLimit {
		return nil, errors.New("Rex request exceeds the input limit")
	}
	return input, nil
}

func decodeResponse(data []byte, operation string) (response, error) {
	var value response
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&value); err != nil {
		return value, errors.New("response is not a JSON envelope")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return value, errors.New("response contains trailing output")
	}
	if value.SchemaVersion != 1 || value.Kind != "rex.api-response.v1" || value.OK == nil {
		var usage struct {
			Usage string `json:"usage"`
		}
		if json.Unmarshal(data, &usage) == nil && usage.Usage != "" {
			return value, errors.New("external Rex executable does not support the public JSON API (missing api subcommand)")
		}
		return value, errors.New("response envelope does not match the request")
	}
	// Rex omits an unrecognized operation from protocol errors to avoid echoing
	// arbitrary input. Each process handles one request, so no response ID is lost.
	if value.Operation != operation && (*value.OK || value.Operation != "") {
		return value, errors.New("response operation does not match the request")
	}
	if *value.OK {
		if len(value.Result) == 0 || value.Error != nil {
			return value, errors.New("successful response must contain only a result")
		}
	} else if value.Error == nil || value.Error.Name == "" || value.Error.Message == "" || len(value.Result) != 0 {
		return value, errors.New("failed response must contain only a typed error")
	}
	return value, nil
}

// UnmarshalJSON keeps the existing string fields for Go callers and a lossless
// public JSON view for clients whose string model includes unpaired UTF-16 units.
func (e *RemoteError) UnmarshalJSON(raw []byte) error {
	type plain RemoteError
	var value plain
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*e = RemoteError(value)
	var fields struct {
		Name    json.RawMessage `json:"name"`
		Message json.RawMessage `json:"message"`
		Code    json.RawMessage `json:"code,omitempty"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	e.Fields = encoded
	return nil
}
