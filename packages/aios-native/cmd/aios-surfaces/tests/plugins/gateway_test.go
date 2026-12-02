package plugins_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	guestadapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/guests"
	store "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/plugins"
	gw "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/gateway"
	g "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests/graph"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func guestValue(t *testing.T, host g.Host, source string) graph.Value {
	t.Helper()
	admitted, err := g.AdmitExternal("owned-fixture", source)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := host.Invoke(context.Background(), g.Request{Source: admitted, Hook: "fixture"})
	if err != nil || !actual.OK {
		t.Fatal(actual, err)
	}
	value, err := graph.Parse(actual.Value)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// Reexec retains real JS objects in the original Node caller; callbacks cross
// stdio while discovery, protected-field policy and aggregation execute in Go.
func TestContributedGatewayOriginalCaller(t *testing.T) {
	if os.Getenv("AIOS_CALLER_GATEWAY_CHILD") == "1" {
		decoder, encoder := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
		var input struct {
			Root          string
			Body, Context g.View
			Row           json.RawMessage
		}
		if err := decoder.Decode(&input); err != nil {
			t.Fatal(err)
		}
		host := g.Host{Caller: guestadapter.CallerCallbacks{Call: func(ctx context.Context, request g.ViewPrimitiveRequest) (g.ViewPrimitiveResult, error) {
			if err := encoder.Encode(map[string]any{"callback": request}); err != nil {
				return g.ViewPrimitiveResult{}, err
			}
			var reply struct {
				Result g.ViewPrimitiveResult
				Error  string
			}
			if err := decoder.Decode(&reply); err != nil {
				return g.ViewPrimitiveResult{}, err
			}
			if reply.Error != "" {
				return reply.Result, fmt.Errorf("%s", reply.Error)
			}
			return reply.Result, nil
		}}}
		hooks, err := store.New(input.Root).ContributedGatewayHooks(context.Background(), host)
		if err != nil {
			t.Fatal(err)
		}
		result, err := hooks.RequestViews(context.Background(), input.Body, input.Context)
		failure := ""
		if err != nil {
			failure = err.Error()
		}
		var row any
		if err := json.Unmarshal(input.Row, &row); err != nil {
			t.Fatal(err)
		}
		aggregate, err := hooks.Usage(context.Background(), row)
		if err != nil {
			t.Fatal(err)
		}
		if err := encoder.Encode(map[string]any{"done": true, "result": result, "error": failure, "snapshot": hooks.Snapshot(), "aggregate": aggregate}); err != nil {
			t.Fatal(err)
		}
		return
	}
	engine := interpreter(t)
	root := t.TempDir()
	fixture, err := filepath.Abs("caller.test.mjs")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	run, err := process.StartOwned(ctx, process.Spec{Path: engine.Executable.Path, Args: []string{fixture, executable, root, filepath.Dir(engine.Worker.Path)}, Cwd: root, Env: os.Environ()}, io.NopCloser(bytes.NewReader(nil)), &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := run.Wait()
	if err != nil || proof.ChildExit != 0 || !proof.ReadersJoined || !proof.InputJoined || !proof.OwnedTreeGone {
		t.Fatalf("original caller: %v proof=%+v stdout=%s stderr=%s", err, proof, stdout.String(), stderr.String())
	}
	t.Logf("caller-public-observations=%s", stdout.String())
	proofJSON, _ := json.Marshal(proof)
	t.Logf("caller-public-process-proof=%s", proofJSON)
}
func TestContributedGatewayCanonicalRegistryChainAndUsage(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("config/plugins.json", `{"schemaVersion":1,"plugins":[{"id":"alpha","manifest":"alpha","enabled":true},{"id":"broken","manifest":"broken","enabled":true},{"id":"disabled","manifest":"disabled","enabled":false},{"id":"beta","manifest":"beta","enabled":true}]}`)
	write("alpha/manifest.json", `{"schemaVersion":1,"id":"alpha","version":"1.0.0","contributes":{"middleware":[{"source":"function onRequest(body,ctx){if(body.shared!==ctx.shared)throw Error('alias');body.extra='alpha';return body;}"}],"onUsage":[{}]}}`)
	write("beta/manifest.json", `{"schemaVersion":1,"id":"beta","version":"1.0.0","contributes":{"middleware":[{"source":"function onRequest(body){body.extra+='beta';return body;}"},{"source":"function onRequest(body){body.model='forbidden';return body;}"},{"source":"function onRequest(){throw Error('fail-open');}"},{"source":"function onRequest(body){body.extra='discarded';}"}]}}`)
	snapshot, err := store.New(root).GatewaySnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Hooks) != 5 || len(snapshot.Loaded) != 2 || snapshot.Loaded[0] != "alpha" || snapshot.Loaded[1] != "beta" || len(snapshot.UsageCollectors) != 1 {
		t.Fatalf("discovery/order: %+v", snapshot)
	}
	var failed []map[string]any
	if json.Unmarshal(snapshot.Failed, &failed) != nil || len(failed) != 1 || failed[0]["id"] != "broken" {
		t.Fatal(string(snapshot.Failed))
	}
	host := g.Host{Interpreter: interpreter(t)}
	input := guestValue(t, host, `function fixture(){const shared={x:1};return [{model:'frozen',stream:false,shared}, {shared}];}`)
	args, err := input.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	hooks := gw.ContributedGatewayHooks(snapshot, host)
	snapshot.Hooks[0].Source = "throw Error('mutated snapshot')"
	result, err := hooks.Request(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 5 || !result.Results[0].Applied || !result.Results[1].Applied || !result.Results[2].Failed || result.Results[2].Reason != "changed protected field" || !result.Results[3].Failed || result.Results[3].Reason != "hook onRequest threw" || result.Results[4].Applied || result.Results[4].Failed {
		t.Fatalf("chain: %+v", result.Results)
	}
	body, err := graph.Parse(result.Body)
	if err != nil {
		t.Fatal(err)
	}
	extra, err := body.Property("extra")
	if err != nil {
		t.Fatal(err)
	}
	text, ok := extra.String()
	if !ok || text != "alphabeta" {
		t.Fatalf("failed/undefined candidate mutated body: %s", result.Body)
	}
	for _, life := range result.Lifecycles {
		if !life.ReadersJoined || !life.InputJoined || !life.OwnedTreeGone || len(life.Proof) == 0 {
			t.Fatalf("actual guest owner unsettled: %+v", life)
		}
	}
	proofJSON, err := json.Marshal(result.Lifecycles)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("canonical-gateway-process-proofs=%s", proofJSON)
	var row any
	_ = json.Unmarshal([]byte(`{"modelId":"frozen","status":503,"usage":{"prompt_tokens":"3","completion_tokens":2,"prompt_tokens_details":{"cached_tokens":1}}}`), &row)
	aggregate, err := hooks.Usage(context.Background(), row)
	if err != nil {
		t.Fatal(err)
	}
	tokens, _ := aggregate["tokens"].(map[string]any)
	byModel, _ := aggregate["byModel"].(map[string]any)
	frozen, _ := byModel["frozen"].(map[string]any)
	if aggregate["calls"] != float64(1) || aggregate["errors"] != float64(1) || tokens["input_tokens"] != float64(3) || frozen["tokens"] != float64(5) {
		t.Fatal(aggregate)
	}
	rate, err := gw.CacheHitRate(aggregate)
	if err != nil || rate != 0.25 {
		t.Fatal(rate, err)
	}
}

func TestContributedGatewayScalarNullAndStringifyThrows(t *testing.T) {
	host := g.Host{Interpreter: interpreter(t)}
	input := guestValue(t, host, `function fixture(){return [{model:'frozen'},{}];}`)
	args, _ := input.Bytes()
	for _, source := range []string{`function onRequest(){return null;}`, `function onRequest(){return {model:1n};}`, `function onRequest(){const x={};x.self=x;return {model:x};}`} {
		hooks := gw.ContributedGatewayHooks(gw.Snapshot{Hooks: []gw.Hook{{ID: "throws", Source: source}}}, host)
		actual, err := hooks.Request(context.Background(), args)
		if err == nil {
			t.Fatalf("protected JSON failure swallowed: %+v", actual)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	engine := interpreter(t)
	engine.AfterLoad = cancel
	hooks := gw.ContributedGatewayHooks(gw.Snapshot{Hooks: []gw.Hook{{ID: "cancel", Source: `function onRequest(){while(true){}}`}}}, g.Host{Interpreter: engine})
	actual, err := hooks.Request(ctx, args)
	if !errors.Is(err, context.Canceled) || len(actual.Lifecycles) != 1 || !actual.Lifecycles[0].OwnedTreeGone {
		t.Fatal(actual, err)
	}
}

func TestGuestStartupRefusalRetainsCanonicalSettlement(t *testing.T) {
	engine := interpreter(t)
	file := filepath.Join(t.TempDir(), "invalid.exe")
	if err := os.WriteFile(file, []byte("not an executable"), 0600); err != nil {
		t.Fatal(err)
	}
	// Bind the actual invalid executable so identity admission succeeds and the
	// platform startup branch, rather than a metadata check, is exercised.
	bound, err := guestadapter.Bind(file)
	if err != nil {
		t.Fatal(err)
	}
	engine.Executable = bound
	_, life, err := engine.Execute(context.Background(), g.PrimitiveRequest{Operation: "clone", Arguments: g.EmptyArguments})
	var settled interface {
		error
		StartupSettlement() (bool, process.Termination)
	}
	if !errors.As(err, &settled) {
		t.Fatalf("startup settlement missing: %v", err)
	}
	attempted, proof := settled.StartupSettlement()
	if !attempted || !proof.NoLaunch || proof.ChildExit != -1 || proof.CleanupError != nil || !life.ReadersJoined || !life.InputJoined || !life.OwnedTreeGone || life.State != "never-started" || len(life.Proof) == 0 {
		t.Fatalf("startup refusal proof: attempted=%v proof=%+v life=%+v", attempted, proof, life)
	}
}
