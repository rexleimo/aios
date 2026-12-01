package routing_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"
	binding "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment/surfaces/execution"
)

type loopbackTransport func(*http.Request) (*http.Response, error)

func (f loopbackTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFactoryUsesOneCanonicalJudgmentApplication(t *testing.T) {
	for _, mode := range []string{"disabled", "enabled", "missing-credential", "budget", "error-policy-reload"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			env := map[string]string{"HOME": filepath.Join(root, "home"), "AIOS_JUDGMENT_CONFIG": "config/judgment.json"}
			if mode != "missing-credential" {
				env["TYPESAFE_API_KEY"] = "synthetic-loopback-only"
			}
			options := d.Options{CWD: root, HomeDir: env["HOME"], Env: env}
			enabled := mode != "disabled"
			limit := 4
			if mode == "budget" {
				limit = 1
			}
			config, err := d.ApplyOverride(d.DefaultConfig(), "typesafe", c.O("enabled", enabled, "model", "synthetic-loopback-model", "maxCallsPerSession", limit, "timeoutMs", 1000))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = d.WriteConfig(config, options); err != nil {
				t.Fatal(err)
			}
			var requests atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != "/v1/systemone" {
					t.Error("canonical HTTP contract changed")
				}
				if mode == "error-policy-reload" {
					w.WriteHeader(503)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"answers":{"verifiable_evidence":{"type":"noul","noul":0.9}},"model":"synthetic-loopback-model","usage":{}}`)
			}))
			defer server.Close()
			destination, _ := url.Parse(server.URL)
			transport := http.DefaultTransport.(*http.Transport).Clone()
			defer transport.CloseIdleConnections()
			client := &http.Client{Transport: loopbackTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != d.Endpoint {
					t.Error("vendor endpoint was replaced by a private policy")
				}
				r = r.Clone(r.Context())
				endpoint := *r.URL
				r.URL = &endpoint
				r.URL.Scheme, r.URL.Host, r.Host = destination.Scheme, destination.Host, destination.Host
				return transport.RoundTrip(r)
			})}
			caller := turn.LaunchContext{CWD: root}
			for key, value := range env {
				caller.Env = append(caller.Env, key+"="+value)
			}
			factory := adapters.Factory{JudgmentHTTPClient: client}
			deps, owner := factory.Dependencies(root, caller, io.Discard, io.Discard, nil)
			defer owner.Close()
			if _, ok := deps.Judgment.(binding.ApplicationGate); !ok {
				t.Fatalf("factory bound another gate: %T", deps.Judgment)
			}
			if mode == "disabled" {
				// Exercise the exact legacy production entry with default Factory.
				var originalOwner interface{ Close() error }
				deps, originalOwner = adapters.Dependencies(root, caller, io.Discard, io.Discard, nil)
				defer originalOwner.Close()
			}
			command := json.RawMessage(`{"activationId":"factory-fixture","capabilityId":"synthetic","stageId":"green","provider":{"kind":"skill","id":"rex-tdd"}}`)
			output := "AIOS_REX_EVIDENCE=" + `{"schemaVersion":1,"activationId":"factory-fixture","evidence":[{"kind":"synthetic-measurement","refs":["fixture:owned"]}]}`
			if !enabled || mode == "missing-credential" {
				command, output = json.RawMessage("malformed"), "malformed"
			}
			first, err := deps.Judgment.Evaluate(context.Background(), command, output)
			if err != nil {
				t.Fatal(err)
			}
			if !enabled || mode == "missing-credential" {
				if first.Gate != "disabled" || requests.Load() != 0 {
					t.Fatal("disabled/unavailable gate spent or parsed", first, requests.Load())
				}
			} else if mode == "error-policy-reload" {
				if first.Decision != "hold" || !strings.Contains(first.Reason, "onJudgmentError=hold") {
					t.Fatal(first)
				}
				config, err = d.ApplyOverride(config, "typesafe", c.O("onJudgmentError", "allow"))
				if err != nil {
					t.Fatal(err)
				}
				if _, err = d.WriteConfig(config, options); err != nil {
					t.Fatal(err)
				}
				second, err := deps.Judgment.Evaluate(context.Background(), command, output)
				if err != nil || second.Decision != "advance" || !strings.Contains(second.Reason, "onJudgmentError=allow") || requests.Load() != 2 {
					t.Fatal(second, err, requests.Load())
				}
			} else {
				if first.Decision != "advance" || first.Gate != "judgment" || requests.Load() != 1 {
					t.Fatal(first, requests.Load())
				}
				if mode == "budget" {
					second, err := deps.Judgment.Evaluate(context.Background(), command, output)
					if err != nil || second.Decision != "hold" || !strings.Contains(second.Reason, "budget-calls-exceeded") || requests.Load() != 1 {
						t.Fatal("factory replaced canonical session budget", second, err, requests.Load())
					}
				}
			}
			t.Logf("ACTUAL_FACTORY_JUDGMENT mode=%s loopbackRequests=%d gate=%s decision=%s liveModel=false", mode, requests.Load(), first.Gate, first.Decision)
		})
	}
}
