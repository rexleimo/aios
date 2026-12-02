// Package wire preserves the Console HTTP envelope without owning domain policy.
package wire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

func marshalJSON(body any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(body); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func JSON(w http.ResponseWriter, status int, body any, noStore bool) {
	raw, err := marshalJSON(body)
	if err != nil {
		status = http.StatusInternalServerError
		raw = []byte(`{"error":"serialization-failed"}`)
	}
	if w.Header().Get("content-type") == "" {
		w.Header().Set("content-type", "application/json; charset=utf-8")
	}
	if noStore {
		w.Header().Set("cache-control", "no-store")
	}
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func ReadObject(request *http.Request, maxBytes int64) (map[string]any, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("invalid-body")
	}
	defer request.Body.Close()
	var reader io.Reader = request.Body
	if maxBytes > 0 {
		if request.ContentLength > maxBytes {
			return nil, fmt.Errorf("body-limit")
		}
		reader = io.LimitReader(request.Body, maxBytes+1)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if maxBytes > 0 && int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("body-limit")
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("invalid-body")
	}
	obj, ok := parsed.(map[string]any)
	if !ok || obj == nil {
		return nil, fmt.Errorf("invalid-body")
	}
	return obj, nil
}

func Frame(w io.Writer, event string, payload any) error {
	raw, err := marshalJSON(payload)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
	if flush, ok := w.(http.Flusher); ok {
		flush.Flush()
	}
	return err
}
