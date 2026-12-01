package interception_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	i "github.com/rexleimo/aios/packages/aios-native/internal/interception"
)

func TestCallObservationPublicOracle(t *testing.T) {
	cases := []string{
		`{"result":null}`, `{"result":[]}`, `{"result":{}}`, `{"result":{"content":[]}}`,
		`{"result":{"content":[null,[],1,"x",{}, {"type":"text","text":{"x":1}}, {"type":"text","text":["a",null,2]}, {"type":"text","text":"\ud800😀\udfff"}]}}`,
		`{"result":{"content":[{"type":"image","mimeType":"image/png","data":"BINARY_SENTINEL"},{"type":"audio","mime_type":"audio/wav","data":"😀\ud800"},{"type":"resource","resource":{"uri":"file:///fixture","blob":"Zm9v","mimeType":"application/pdf"}},{"type":"resource","resource":null},{"type":"other","data":"BINARY_SENTINEL","payload":"BINARY_SENTINEL","blob":"BINARY_SENTINEL","base64":"BINARY_SENTINEL","z":1,"\ue000":2,"😀":3,"a":0}]}}`,
		`{"result":{"content":[{"type":{},"mimeType":true,"data":{}},{"type":"resource","resource":{"uri":[1,2],"mime_type":[],"blob":false,"data":123}},{"type":"image","mimeType":{},"data":[1,2,3]}]}}`,
	}
	for n, input := range cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) { differential(t, "observe-tool-call", input, false) })
	}
}
func TestAttachMetadataPreservesTokensAndUnknownFields(t *testing.T) {
	input := []byte(`{"z":1000000000000000128,"id":1e400,"content":[{"type":"image","data":"BINARY_BODY","unknown":{"z":1,"a":-0}}],"_meta":{"other":1e400,"_meta":false,"aios":"old"},"unknown":"\ud800"}`)
	packet := []byte(`{"type":"aios.compact_packet","version":1}`)
	actual, err := i.AttachMetadata(input, packet)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range [][]byte{[]byte(`"z":1000000000000000128`), []byte(`"id":1e400`), []byte(`"other":1e400`), []byte(`"_meta":false`), []byte(`"a":-0`), []byte(`"unknown":"\ud800"`), packet} {
		if !bytes.Contains(actual, token) {
			t.Fatalf("token %s lost in %s", token, actual)
		}
	}
	for _, malformed := range []string{`null`, `[]`, `[1,2]`, `true`, `"result"`, `3`} {
		got, err := i.AttachMetadata([]byte(malformed), []byte(`invalid`))
		if err != nil || string(got) != malformed {
			t.Fatalf("non-record %s: %s %v", malformed, got, err)
		}
	}
	for _, meta := range []string{`null`, `[]`, `false`, `"text"`, `123`} {
		input := fmt.Sprintf(`{"content":[],"_meta":%s}`, meta)
		got, err := i.AttachMetadata([]byte(input), packet)
		if err != nil {
			t.Fatal(err)
		}
		checkJSON(t, got, `{"content":[],"_meta":{"aios":`+string(packet)+`}}`)
	}
}
func TestBinaryObservationNeverEntersRefOrMetrics(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	root := t.TempDir()
	observation, err := i.ObserveToolCall([]byte(`{"content":[{"type":"image","data":"BINARY_BODY_DO_NOT_STORE","mimeType":"image/png"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	input := object(t, `{"request":{"kind":"mcp.tools_call","payload":{}},"thresholds":{"minRawBytes":0},"metrics":{"enabled":true},"now":"`+fixedClock+`"}`)
	v := parse(t, input)
	r := v.Get("request")
	payload := r.Get("payload")
	payload.Set("output", parse(t, fmt.Sprintf(`%q`, observation)))
	r.Set("payload", payload)
	v.Set("request", r)
	if _, err = i.Transform(context.Background(), "tool-result", []byte(encode(t, v)), root); err != nil {
		t.Fatal(err)
	}
	for name, body := range files(t, root) {
		if bytes.Contains([]byte(body), []byte("BINARY_BODY_DO_NOT_STORE")) {
			t.Fatalf("binary leaked to %s", name)
		}
	}
}
