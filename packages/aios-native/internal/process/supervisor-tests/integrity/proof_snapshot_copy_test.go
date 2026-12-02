package integrity_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
)

func TestJobProofSnapshotCopiesNonemptyHistory(t *testing.T) {
	// Auxiliary finite unit data only, not claimed as actual Job observations.
	source := &supervisor.JobProof{
		Authority: "auxiliary-synthetic", ResourceClean: true, JobClosed: true,
		Frozen: true, InventorySealed: true, AccountingObserved: true,
		FinalAccountingObserved: true, MembershipStable: true,
		TotalProcesses: 3, FinalTotalProcesses: 3, FinalActiveProcesses: 0,
		HeldHandles: 1, VerifiedHeldHandles: 1, SignaledHeldHandles: 1,
		BirthNotifications: 3, HistoricalCoverage: "partial",
		UnavailableHistorical: []supervisor.HistoricalGap{{PID: 101, ErrorCode: 87}, {PID: 202, ErrorCode: 87}},
	}
	want := *source
	want.UnavailableHistorical = []supervisor.HistoricalGap{{PID: 101, ErrorCode: 87}, {PID: 202, ErrorCode: 87}}
	first, second := source.Snapshot(), source.Snapshot()
	beforeJSON, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range []*supervisor.JobProof{first, second} {
		afterJSON, err := json.Marshal(snapshot)
		if err != nil || !bytes.Equal(beforeJSON, afterJSON) {
			t.Fatal("nonempty proof JSON representation changed", err)
		}
	}
	if first == source || second == source || first == second || !reflect.DeepEqual(*first, want) || !reflect.DeepEqual(*second, want) {
		t.Fatal("snapshot did not preserve original values in independent records")
	}
	if &first.UnavailableHistorical[0] == &source.UnavailableHistorical[0] || &second.UnavailableHistorical[0] == &source.UnavailableHistorical[0] || &first.UnavailableHistorical[0] == &second.UnavailableHistorical[0] {
		t.Fatal("nonempty history backing array aliases source or another caller")
	}
	first.Authority, first.ResourceClean, first.HistoricalCoverage = "first-caller", false, "first-caller-coverage"
	first.TotalProcesses, first.FinalActiveProcesses = 999, 99
	first.UnavailableHistorical[0].PID = 999
	first.UnavailableHistorical[1].ErrorCode = 5
	if !reflect.DeepEqual(*source, want) || !reflect.DeepEqual(*second, want) {
		t.Fatal("first caller mutated original cached facts or second snapshot")
	}
	firstValue := *first
	firstValue.UnavailableHistorical = append([]supervisor.HistoricalGap{}, first.UnavailableHistorical...)
	second.Authority = "second-caller"
	second.UnavailableHistorical[0].ErrorCode = 6
	second.UnavailableHistorical[1].PID = 0
	third := source.Snapshot()
	if !reflect.DeepEqual(*first, firstValue) || !reflect.DeepEqual(*source, want) || !reflect.DeepEqual(*third, want) || third == first || third == second {
		t.Fatal("later caller changed earlier caller data or cached source")
	}
	if &third.UnavailableHistorical[0] == &source.UnavailableHistorical[0] || &third.UnavailableHistorical[0] == &first.UnavailableHistorical[0] || &third.UnavailableHistorical[0] == &second.UnavailableHistorical[0] {
		t.Fatal("third snapshot reused another nonempty backing array")
	}
	t.Log("auxiliary production Snapshot method: nonempty backing arrays and scalar facts independent across three callers")
}

func TestJobProofSnapshotPreservesNilAndEmptyHistory(t *testing.T) {
	var absent *supervisor.JobProof
	if absent.Snapshot() != nil {
		t.Fatal("nil POSIX proof became a Windows proof")
	}
	posixJSON, err := json.Marshal(process.Termination{JobProof: absent.Snapshot()})
	if err != nil || bytes.Contains(posixJSON, []byte(`"jobProof"`)) {
		t.Fatal("nil POSIX proof lost omitempty", err)
	}
	for _, history := range [][]supervisor.HistoricalGap{nil, {}} {
		source := &supervisor.JobProof{UnavailableHistorical: history}
		copy := source.Snapshot()
		if copy == nil || copy == source || (copy.UnavailableHistorical == nil) != (history == nil) || len(copy.UnavailableHistorical) != 0 {
			t.Fatal("nil/empty history semantics changed")
		}
		beforeJSON, err := json.Marshal(source)
		if err != nil {
			t.Fatal(err)
		}
		afterJSON, err := json.Marshal(copy)
		if err != nil || !bytes.Equal(beforeJSON, afterJSON) {
			t.Fatal("nil/empty proof JSON bytes changed", err)
		}
		wantShape := []byte(`"unavailableHistorical":[]`)
		if history == nil {
			wantShape = []byte(`"unavailableHistorical":null`)
		}
		if !bytes.Contains(afterJSON, wantShape) {
			t.Fatal("nil/empty history representation changed", string(afterJSON))
		}
		copy.UnavailableHistorical = append(copy.UnavailableHistorical, supervisor.HistoricalGap{PID: 1})
		if len(source.UnavailableHistorical) != 0 {
			t.Fatal("caller slice-header mutation changed cached history")
		}
	}
	t.Log("nil POSIX proof omitted; nil history stays null; nonnil-empty history stays []; JSON bytes preserved")
}

func TestJobProofSnapshotMutableFieldInventory(t *testing.T) {
	proofType := reflect.TypeOf(supervisor.JobProof{})
	gapType := reflect.TypeOf(supervisor.HistoricalGap{})
	for i := 0; i < proofType.NumField(); i++ {
		field := proofType.Field(i)
		switch field.Type.Kind() {
		case reflect.Bool, reflect.String, reflect.Uint32:
		case reflect.Slice:
			if field.Name != "UnavailableHistorical" || field.Type.Elem() != gapType {
				t.Fatalf("unreviewed mutable proof field %s", field.Name)
			}
		default:
			t.Fatalf("proof field %s requires a new copy-policy review", field.Name)
		}
	}
	for i := 0; i < gapType.NumField(); i++ {
		if field := gapType.Field(i); field.Type.Kind() != reflect.Uint32 {
			t.Fatalf("historical field %s requires recursive copy-policy review", field.Name)
		}
	}
}
