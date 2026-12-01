package plugins_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	g "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
)

func TestCanonicalGuestCloneGraphAndTypedFailure(t *testing.T) {
	host := g.Host{Interpreter: interpreter(t)}
	graph := g.Graph(`{"schema":"aios.external-guest.graph.v1","root":{"ref":0},"nodes":[{"id":0,"tag":"object","fields":[[{"tag":"string","units":[115,101,108,102]},{"ref":0}],[{"tag":"string","units":[115,104,97,114,101,100]},{"ref":1}],[{"tag":"string","units":[109,97,112]},{"ref":2}],[{"tag":"string","units":[115,101,116]},{"ref":3}],[{"tag":"string","units":[97,114,114]},{"ref":4}],[{"tag":"string","units":[122,101,114,111]},{"tag":"number","bits":"8000000000000000"}],[{"tag":"string","units":[98,105,103]},{"tag":"bigint","value":"9007199254740993"}],[{"tag":"string","units":[108,111,110,101]},{"tag":"string","units":[55296]}],[{"tag":"string","units":[117,110,100,101,102]},{"tag":"undefined"}]]},{"id":1,"tag":"object","fields":[[{"tag":"string","units":[120]},{"tag":"number","bits":"3ff0000000000000"}]]},{"id":2,"tag":"map","entries":[[{"ref":1},{"ref":0}]]},{"id":3,"tag":"set","values":[{"ref":1}]},{"id":4,"tag":"array","length":4,"fields":[[{"tag":"string","units":[50]},{"ref":1}]]}]}`)
	before := append(g.Graph(nil), graph...)
	cloned, life, err := host.Clone(context.Background(), graph)
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual any
	if json.Unmarshal(graph, &expected) != nil || json.Unmarshal(cloned, &actual) != nil || !reflect.DeepEqual(expected, actual) {
		t.Fatalf("reference/UTF16/sparse/non-JSON clone changed: %s", cloned)
	}
	if string(graph) != string(before) || !life.ReadersJoined || !life.InputJoined || !life.OwnedTreeGone || len(life.Proof) == 0 {
		t.Fatal("clone input or owner settlement changed")
	}
	_, life, err = host.Clone(context.Background(), g.Graph(`{"schema":"aios.external-guest.graph.v1","root":{"tag":"uncloneable-function"},"nodes":[]}`))
	var failure *g.Failure
	if !errors.As(err, &failure) || failure.Phase != "clone-arguments" || failure.Name != "DataCloneError" || !life.OwnedTreeGone {
		t.Fatalf("uncloneable failure lost: %#v %+v", err, life)
	}
}

func TestCanonicalGuestPhaseProjectionAndAfterLoadCancellation(t *testing.T) {
	for _, row := range []struct{ source, phase string }{
		{"function {", "compile"},
		{"eval('1');", "load"},
		{"function onRequest(){throw Error('fixture');}", "invoke"},
		{"function onRequest(){return function(){};}", "clone-result"},
	} {
		source, err := g.AdmitExternal("owned-phase-fixture", row.source)
		if err != nil {
			t.Fatal(err)
		}
		result, err := (g.Host{Interpreter: interpreter(t)}).Invoke(context.Background(), g.Request{Source: source, Hook: "onRequest"})
		if err != nil || result.OK || result.Failure == nil || result.Failure.Phase != row.phase || !result.Lifecycle.OwnedTreeGone {
			t.Fatalf("phase %s: %+v %v", row.phase, result, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	safety := time.AfterFunc(5*time.Second, cancel)
	defer safety.Stop()
	loaded := make(chan struct{}, 1)
	engine := interpreter(t)
	engine.AfterLoad = func() { loaded <- struct{}{}; cancel() }
	source, err := g.AdmitExternal("owned-cancellation-fixture", "function onRequest(){while(true){}}")
	if err != nil {
		t.Fatal(err)
	}
	result, err := (g.Host{Interpreter: engine}).Invoke(ctx, g.Request{Source: source, Hook: "onRequest"})
	select {
	case <-loaded:
	default:
		t.Fatal("source-load barrier was not observed")
	}
	if !errors.Is(err, context.Canceled) || result.Error != "" || !result.Lifecycle.ReadersJoined || !result.Lifecycle.InputJoined || !result.Lifecycle.OwnedTreeGone || len(result.Lifecycle.Proof) == 0 {
		t.Fatalf("cancel conflated with hook error: %+v %v", result, err)
	}
}

func TestCanonicalGuestCloneRichTypes(t *testing.T) {
	host := g.Host{Interpreter: interpreter(t)}
	source, err := g.AdmitExternal("owned-rich-graph-fixture", `function onRequest(){
const buffer=new ArrayBuffer(8);const view=new Uint16Array(buffer,2,2);view[0]=17;
const re=/fixture/gi;re.lastIndex=7;
const root={date:new Date(0),re,buffer,view};root.error=new TypeError('fixture',{cause:root});return root;
}`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := host.Invoke(context.Background(), g.Request{Source: source, Hook: "onRequest"})
	if err != nil || !result.OK {
		t.Fatalf("rich guest graph: %+v %v", result, err)
	}
	cloned, life, err := host.Clone(context.Background(), result.Value)
	if err != nil || !life.OwnedTreeGone {
		t.Fatal(err, life)
	}
	var before, after any
	if json.Unmarshal(result.Value, &before) != nil || json.Unmarshal(cloned, &after) != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("rich clone identity changed: %s -> %s", result.Value, cloned)
	}
	var graph struct {
		Nodes []struct {
			Tag            string
			Buffer         struct{ Ref int }
			Cause          struct{ Ref int }
			Offset, Length int
			Flags          string
		}
	}
	if err := json.Unmarshal(cloned, &graph); err != nil {
		t.Fatal(err)
	}
	tags := map[string]int{}
	for index, node := range graph.Nodes {
		tags[node.Tag] = index
	}
	for _, kind := range []string{"date", "regexp", "buffer", "view", "error"} {
		if _, ok := tags[kind]; !ok {
			t.Fatal("missing graph type", kind)
		}
	}
	view := graph.Nodes[tags["view"]]
	if view.Buffer.Ref != tags["buffer"] || view.Offset != 2 || view.Length != 2 || graph.Nodes[tags["error"]].Cause.Ref != 0 || graph.Nodes[tags["regexp"]].Flags != "gi" {
		t.Fatal("buffer/view/error/regexp identity lost", graph)
	}
}
