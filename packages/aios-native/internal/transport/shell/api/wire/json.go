// Package wire preserves the Console HTTP envelope without owning domain policy.
package wire

import (
	"fmt"
	"io"
	"net/http"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func JSON(w http.ResponseWriter, status int, body any, noStore bool) {
	bytes, err := text16.Marshal(body)
	if err != nil {
		status = http.StatusInternalServerError
		bytes = []byte(`{"error":"serialization-failed"}`)
	}
	if w.Header().Get("content-type") == "" {
		w.Header().Set("content-type", "application/json; charset=utf-8")
	}
	if noStore {
		w.Header().Set("cache-control", "no-store")
	}
	w.WriteHeader(status)
	_, _ = w.Write(bytes)
}
func ReadObject(request *http.Request, maxBytes int64) (j.Value, error) {
	if request.Body == nil {
		return j.Value{}, fmt.Errorf("invalid-body")
	}
	defer request.Body.Close()
	var reader io.Reader = request.Body
	if maxBytes > 0 {
		if request.ContentLength > maxBytes {
			return j.Value{}, fmt.Errorf("body-limit")
		}
		reader = io.LimitReader(request.Body, maxBytes+1)
	}
	bytes, err := io.ReadAll(reader)
	if err != nil {
		return j.Value{}, err
	}
	if maxBytes > 0 && int64(len(bytes)) > maxBytes {
		return j.Value{}, fmt.Errorf("body-limit")
	}
	value, err := j.Parse([]byte(text16.DecodeUTF8(bytes)))
	if err != nil || value.Kind != j.Object {
		return j.Value{}, fmt.Errorf("invalid-body")
	}
	return value, nil
}
func Frame(w io.Writer, event string, payload any) error {
	bytes, err := text16.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, bytes)
	if flush, ok := w.(http.Flusher); ok {
		flush.Flush()
	}
	return err
}
