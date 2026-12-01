package text16_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestEveryUTF16UnitSurvivesJSON(t *testing.T) {
	units := make([]uint16, 1<<16)
	for i := range units {
		units[i] = uint16(i)
	}
	text := text16.FromUnits(units)
	if got := text16.Units(text); !reflect.DeepEqual(got, units) {
		t.Fatal("UTF-16 conversion changed code units")
	}
	encoded, err := text16.Quote(text)
	if err != nil {
		t.Fatal(err)
	}
	// Node parses the actual JSON; numeric units cross no string decoder.
	command := exec.Command("node", "-e", `let s='';process.stdin.setEncoding('utf8');for await(const p of process.stdin)s+=p;const x=JSON.parse(s);console.log(JSON.stringify(Array.from({length:x.length},(_,i)=>x.charCodeAt(i))));`)
	command.Stdin = bytes.NewReader(encoded)
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node oracle: %v: %s", err, raw)
	}
	var got []uint16
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, units) {
		t.Fatal("JSON changed UTF-16 units in Node")
	}
	decoded, err := text16.Decode(encoded)
	if err != nil || !reflect.DeepEqual(text16.Units(decoded.(string)), units) {
		t.Fatalf("lossless decode: %v", err)
	}
}

func TestPlainTextUsesNodeReplacementEncoding(t *testing.T) {
	units := []uint16{'a', 0xd800, 0xd83d, 0xde00, 0xdc00, 0, '\\', 'u', 'd', '8', '0', '0'}
	encoded, _ := json.Marshal(units)
	command := exec.Command("node", "-e", `let s='';process.stdin.setEncoding('utf8');for await(const p of process.stdin)s+=p;process.stdout.write(Buffer.from(String.fromCharCode(...JSON.parse(s))),'utf8');`)
	command.Stdin = bytes.NewReader(encoded)
	want, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node oracle: %v: %s", err, want)
	}
	if got := []byte(text16.UTF8(text16.FromUnits(units))); !bytes.Equal(got, want) {
		t.Fatalf("UTF-8 got %x want %x", got, want)
	}
}
