package reconstruction_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/mcp"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/integrations"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

func TestOriginalIntegrationVectors31(t *testing.T) {
	var corpus struct {
		Rows []struct {
			ID, Operation                     string
			Request, Observed, FrozenExpected json.RawMessage
		}
	}
	if err := json.Unmarshal(mustRead(t, "testdata/original-integrations.json"), &corpus); err != nil {
		t.Fatal(err)
	}
	for _, row := range corpus.Rows {
		t.Run(row.ID, func(t *testing.T) {
			request := jsonRequest(t, map[string]any{"operation": row.Operation, "request": row.Request})
			var output bytes.Buffer
			if err := entry.RunSDK(context.Background(), bytes.NewReader(append(request, '\n')), &output); err != nil {
				t.Fatal(err)
			}
			actual, err := v.Parse(bytes.TrimSpace(output.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			expected, err := v.Parse(row.Observed)
			if err != nil {
				t.Fatal(err)
			}
			if !v.Equal(actual, expected) {
				t.Fatalf("Original Node mismatch\nwant %s\ngot %s", row.Observed, output.Bytes())
			}
			if len(row.FrozenExpected) > 0 {
				frozen, err := v.Parse(row.FrozenExpected)
				if err != nil {
					t.Fatal(err)
				}
				if !v.Equal(actual, frozen) {
					t.Fatalf("UNRESOLVED frozen/original contract conflict; original comparison passed, frozen assertion retained\nfrozen %s\nactual %s", row.FrozenExpected, output.Bytes())
				}
			}
		})
	}
}

func TestOriginalFormatGrammarTransform82(t *testing.T) {
	raw, err := os.ReadFile("testdata/original-format-oracles.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Rows []struct {
			ID        string          `json:"id"`
			Operation string          `json:"operation"`
			Request   json.RawMessage `json:"request"`
			Observed  json.RawMessage `json:"observed"`
			Tagged    bool            `json:"requiresTaggedInfinity"`
		}
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Rows) != 82 {
		t.Fatalf("Missing original IDs: %d", len(corpus.Rows))
	}
	seen := map[string]bool{}
	for _, row := range corpus.Rows {
		if seen[row.ID] {
			t.Fatalf("Duplicate original ID %s", row.ID)
		}
		seen[row.ID] = true
		t.Run(row.ID, func(t *testing.T) {
			var output bytes.Buffer
			if row.Tagged {
				actual := mcp.Normalize("gemini", v.NewObject(v.Field("startupTimeoutSec", v.NewNumber(math.Inf(1)))))
				wrapped := v.NewObject(v.Field("ok", v.NewBool(true)), v.Field("value", actual))
				encoded, err := wrapped.Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
				output.Write(encoded)
			} else {
				request, err := json.Marshal(struct {
					Operation string          `json:"operation"`
					Request   json.RawMessage `json:"request"`
				}{row.Operation, row.Request})
				if err != nil {
					t.Fatal(err)
				}
				if err := entry.RunSDK(context.Background(), bytes.NewReader(append(request, '\n')), &output); err != nil {
					t.Fatal(err)
				}
			}
			actual, err := v.Parse(bytes.TrimSpace(output.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			expected, err := v.Parse(row.Observed)
			if err != nil {
				t.Fatal(err)
			}
			if !v.Equal(actual, expected) {
				t.Fatalf("Original Node oracle mismatch\nactual: %s\nexpect: %s", output.Bytes(), row.Observed)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, row.Observed); err != nil {
				t.Fatal(err)
			}
			if len(row.ID) >= 7 && row.ID[:7] == "FORMAT-" && !bytes.Equal(bytes.TrimSpace(output.Bytes()), compact.Bytes()) {
				t.Fatalf("Exact original format JSON bytes differ\nactual: %s\nexpect: %s", output.Bytes(), compact.Bytes())
			}
		})
	}
}

func TestOriginalIntegrationFilesystemAndProbe(t *testing.T) {
	t.Run("INTEGRATION-ENDPOINT-HASH", func(t *testing.T) {
		var row struct {
			Arrange struct {
				Files []struct {
					Path  string
					State struct{ Base64 string }
				}
				Desired *v.Value
			}
			Expect struct {
				Ownership, CorruptLedgerRead                                      string
				ClientBytesUnchanged, FingerprintsIgnoreTimeout, ProbeNotExecuted bool
			}
		}
		decodeFrozen(t, "INTEGRATION-ENDPOINT-HASH", &row)
		root := t.TempDir()
		for _, file := range row.Arrange.Files {
			raw, err := base64.StdEncoding.DecodeString(file.State.Base64)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(root, file.Path), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		var calls atomic.Int32
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "must not probe", 503) }))
		defer server.Close()
		owner := entry.NewIntegrationWithHTTP(server.Client())
		ledgerPath := filepath.Join(root, "integration-ledger.json")
		beforeConfig := mustRead(t, filepath.Join(root, "client.json"))
		beforeLedger := mustRead(t, ledgerPath)
		ledger, err := owner.ReadLedger(context.Background(), ledgerPath, "sample")
		if err != nil {
			t.Fatal(err)
		}
		if len(ledger.Get("entries").Keys()) != 0 || ledger.Get("skill").Kind != v.Null {
			t.Fatal("Corrupt ledger did not normalize to empty")
		}
		integration := v.NewObject(v.Field("id", v.NewString("sample")), v.Field("mcp", v.NewObject(v.Field("serverName", v.NewString("owned")), v.Field("url", row.Arrange.Desired.Get("url").Clone()))))
		result, err := owner.RegisterConfig(context.Background(), integrations.ConfigRequest{Client: "workbuddy", FilePath: filepath.Join(root, "client.json"), Integration: integration}, ledger)
		if err != nil {
			t.Fatal(err)
		}
		if result.Get("status").Text != row.Expect.Ownership {
			t.Fatalf("Wrong ownership: %s", result.Get("status").Text)
		}
		actual, _ := v.Parse([]byte(`{"url":"https://fixture.invalid/docs","timeout":1}`))
		if integrations.Fingerprint(actual) != integrations.Fingerprint(row.Arrange.Desired) {
			t.Fatal("Timeout entered endpoint fingerprint")
		}
		if !bytes.Equal(beforeConfig, mustRead(t, filepath.Join(root, "client.json"))) || !bytes.Equal(beforeLedger, mustRead(t, ledgerPath)) || calls.Load() != 0 {
			t.Fatal("Inspection mutated fixture or probed")
		}
	})
	t.Run("INTEGRATION-PROBE-PARTIAL", func(t *testing.T) {
		var row struct {
			Arrange struct{ Entry *v.Value }
			Expect  struct {
				ReportProbeOK, OverallOK, AlreadyAppliedConfigRetained, NoMCPAggregateRollback bool
				RetryCount                                                                     int
			}
		}
		decodeFrozen(t, "INTEGRATION-PROBE-PARTIAL", &row)
		root := t.TempDir()
		var calls atomic.Int32
		bodies := make(chan []byte, 2)
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			bodies <- body
			if r.Method != "POST" || r.Header.Get("content-type") != "application/json" || r.Header.Get("accept") != "application/json, text/event-stream" {
				t.Error("Original HTTP protocol lost")
			}
			http.Error(w, "fixture probe refused", 503)
		}))
		defer server.Close()
		client := server.Client()
		defer client.CloseIdleConnections()
		client.Transport.(*http.Transport).Proxy = nil
		client.Transport.(*http.Transport).TLSClientConfig.ServerName = server.Certificate().DNSNames[0]
		dialer := &net.Dialer{}
		client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, address string) (netConn net.Conn, err error) {
			return dialer.DialContext(ctx, network, server.Listener.Addr().String())
		}
		owner := entry.NewIntegrationWithHTTP(client)
		request := integrations.ConfigRequest{Client: "workbuddy", Scope: "global", FilePath: filepath.Join(root, "mcp.json"), LedgerPath: filepath.Join(root, "integrations", "sample.json"), Integration: row.Arrange.Entry}
		result, err := owner.AddConfig(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if result.Get("ok").Bool != row.Expect.OverallOK || result.Get("report").Get("probe").Get("status").Text != "unreachable" {
			raw, _ := result.Encode("", false)
			t.Fatalf("Wrong probe verdict: %s", raw)
		}
		if calls.Load() != 1 {
			t.Fatalf("Unexpected retry count: %d", calls.Load())
		}
		payload, err := v.Parse(<-bodies)
		if err != nil {
			t.Fatal(err)
		}
		if payload.Get("method").Text != "initialize" || payload.Get("params").Get("protocolVersion").Text != "2024-11-05" {
			t.Fatal("Wrong actual handshake")
		}
		config, err := v.Parse(mustRead(t, request.FilePath))
		if err != nil {
			t.Fatal(err)
		}
		if config.Get("mcpServers").Get("sample").Get("url").Text != row.Arrange.Entry.Get("mcp").Get("url").Text {
			t.Fatal("Applied configuration rolled back")
		}
		ledger, err := owner.ReadLedger(context.Background(), request.LedgerPath, "sample")
		if err != nil {
			t.Fatal(err)
		}
		if ledger.Get("entries").Get("workbuddy").Get("fingerprint").Text == "" {
			t.Fatal("Applied ledger evidence lost")
		}
	})
}
