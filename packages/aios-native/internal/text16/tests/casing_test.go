package text16_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestRootLowerOriginalContextAndSurrogateUnits(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"ASCII-AZ\x00", "ascii-az\x00"}, {"", ""},
		{"ΟΣ", "ος"}, {"ΟΣΑ", "οσα"}, {"Σ", "σ"},
		{"ꟋᲉꟌꟚ", "ɤᲊꟍꟛ"}, {"ᲊΣ", "ᲊς"}, {"AΣᲊ", "aσᲊ"},
		{"\u0345Σ", "\u0345σ"}, {"A\u0345Σ", "a\u0345ς"},
		{"AΣ\u0345", "aς\u0345"}, {"AΣ\u0345A", "aσ\u0345a"},
		{"A\u0897Σ", "a\u0897ς"}, {"AΣ\u0897B", "aσ\u0897b"},
		{"İ\u0307\u0301", "i\u0307\u0307\u0301"},
		{"\U00010d50Σ", "\U00010d70ς"}, {"AΣ\U00010d70", "aσ\U00010d70"},
		{"A\x00Σ", "a\x00σ"}, {"AΣ\x00", "aς\x00"},
		{"A" + strings.Repeat("\u0345", 10000) + "Σ", "a" + strings.Repeat("\u0345", 10000) + "ς"},
	} {
		if got := text16.RootLower(test.input); got != test.want {
			t.Fatalf("input %x: got %x want %x", text16.Units(test.input), text16.Units(got), text16.Units(test.want))
		}
	}
	for _, test := range []struct{ input, want []uint16 }{
		{[]uint16{0xd800, 'A', 0xdc00}, []uint16{0xd800, 'a', 0xdc00}},
		{[]uint16{'A', 0xd800, 0x3a3}, []uint16{'a', 0xd800, 0x3c3}},
		{[]uint16{'A', 0x3a3, 0xdc00}, []uint16{'a', 0x3c2, 0xdc00}},
		{[]uint16{0xd800, 0xd801, 0xdc00, 0xdc00}, []uint16{0xd800, 0xd801, 0xdc28, 0xdc00}},
	} {
		got := text16.Units(text16.RootLower(text16.FromUnits(test.input)))
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("input %x: got %x want %x", test.input, got, test.want)
		}
	}
	// Concatenating lossless strings can put a valid pair across a WTF-8 boundary.
	stitched := text16.FromUnits([]uint16{0xd801}) + text16.FromUnits([]uint16{0xdc00})
	if got := text16.Units(text16.RootLower(stitched)); !reflect.DeepEqual(got, []uint16{0xd801, 0xdc28}) {
		t.Fatalf("stitched UTF-16 pair changed: %x", got)
	}
}

func TestPinnedPropertiesKeepScriptSemantics(t *testing.T) {
	if text16.UnicodeVersion != "17.0.0" {
		t.Fatal("unexpected data version")
	}
	if !text16.IsLetter(0x1c8a) || !text16.IsNumber(0x10d40) || !text16.IsCased(0x1c8a) || !text16.IsCaseIgnorable(0x897) {
		t.Fatal("new Unicode 17 properties missing")
	}
	for _, point := range []rune{0x4e00, 0x3042, 0x30a2, 0xac00, 0x2ebf0, 0x323b0} {
		if !text16.IsCJKScript(point) {
			t.Fatalf("Script union omitted U+%X", point)
		}
	}
	for _, point := range []rune{0x30fc, 0x3099, 0xd800, -1, 0x110000, 'A'} {
		if text16.IsCJKScript(point) {
			t.Fatalf("Script_Extensions or invalid point leaked into Script union: U+%X", point)
		}
	}
}

func TestRootLowerDoesNotHideMalformedInternalEncoding(t *testing.T) {
	malformed := "A" + string([]byte{0xff}) + "Σ"
	if got := text16.RootLower(malformed); got != malformed {
		t.Fatal("invalid internal bytes were silently normalized")
	}
	if _, err := text16.Marshal(text16.RootLower(malformed)); err == nil {
		t.Fatal("casing hid invalid bytes from the JSON boundary")
	}
}

func TestRootUpperFullMappingsAndRootLocale(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"", ""}, {"ascii-az\x00", "ASCII-AZ\x00"}, {"straße ﬃ ﬄ", "STRASSE FFI FFL"},
		{"ΐ", "Ι\u0308\u0301"}, {"ᾀ", "ἈΙ"}, {"և", "ԵՒ"}, {"ǰ", "J\u030c"},
		{"iıİ\u0307", "IIİ\u0307"}, {"i\u0307\u0301", "I\u0307\u0301"},
		{"σςΣ", "ΣΣΣ"}, {"a\u0345σ\u0897", "AΙΣ\u0897"},
		{"\U00010d70ꟍꟛ", "\U00010d50ꟌꟚ"},
	} {
		if got := text16.RootUpper(test.input); got != test.want {
			t.Fatalf("input %x: got %x want %x", text16.Units(test.input), text16.Units(got), text16.Units(test.want))
		}
	}
}

func TestRootUpperOriginalSurrogateUnits(t *testing.T) {
	for _, test := range []struct{ input, want []uint16 }{
		{[]uint16{0xd800, 'a', 0xdc00}, []uint16{0xd800, 'A', 0xdc00}},
		{[]uint16{0xd800, 0xd801, 0xdc28, 0xdc00}, []uint16{0xd800, 0xd801, 0xdc00, 0xdc00}},
		{[]uint16{0xdc00, 0x00df, 0xd800}, []uint16{0xdc00, 'S', 'S', 0xd800}},
	} {
		got := text16.Units(text16.RootUpper(text16.FromUnits(test.input)))
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("input %x: got %x want %x", test.input, got, test.want)
		}
	}
	stitched := text16.FromUnits([]uint16{0xd801}) + text16.FromUnits([]uint16{0xdc28})
	if got := text16.Units(text16.RootUpper(stitched)); !reflect.DeepEqual(got, []uint16{0xd801, 0xdc00}) {
		t.Fatalf("stitched UTF16 pair changed: %x", got)
	}
}

func TestRootUpperDoesNotHideMalformedInternalEncoding(t *testing.T) {
	for _, bytes := range [][]byte{{0xff}, {0xc0, 0xaf}, {0xe2, 0x82}, {0xf4, 0x90, 0x80, 0x80}} {
		input := "a" + string(bytes) + "ß"
		if got := text16.RootUpper(input); got != input {
			t.Fatal("invalid internal bytes were silently normalized")
		}
		if _, err := text16.Marshal(text16.RootUpper(input)); err == nil {
			t.Fatal("uppercase hid malformed input from JSON boundary")
		}
	}
}

const upperOracle = `
import fs from 'node:fs';
import path from 'node:path';
import {createHash} from 'node:crypto';
if(process.versions.node!=='24.16.0'||process.versions.icu!=='78.3'||process.versions.unicode!=='17.0')throw Error('Official Node24.16 ICU78.3 Unicode17 required');
const folder=process.argv[1],groups={};
for(const name of ['all','contexts','mixed','surrogates'])groups[name]={chunks:[],count:0};
function record(name,text){const value=text.toUpperCase(),data=Buffer.allocUnsafe(4+value.length*2);data.writeUInt32LE(value.length,0);for(let i=0;i<value.length;i++)data.writeUInt16LE(value.charCodeAt(i),4+i*2);groups[name].chunks.push(data);groups[name].count++;}
for(let cp=0;cp<0x110000;cp++){
 const text=String.fromCodePoint(cp);record('all',text);
 if(/\p{Cased}|\p{Case_Ignorable}/u.test(text)||text.toUpperCase()!==text)for(const input of [text+'σ','aσ'+text,'a'+text+'ß','i\u0307'+text+'ı','\ud800'+text+'\udc00','ᾀ'+text+'ΐ',text+'\u0345\u0307','a\u0897'+text+'Σ'])record('contexts',input);
}
for(let unit=0xd800;unit<=0xdfff;unit++){const text=String.fromCharCode(unit);for(const input of ['\ud800'+text+'\udc00',text+'aß','\ud801'+text+'\udc28','i\u0307'+text+'ς'])record('surrogates',input);}
let seed=0x9e3779b9;
for(let row=0;row<16384;row++){const units=[];for(let i=0;i<24;i++){seed=(Math.imul(seed,1664525)+1013904223)>>>0;units.push(seed&0xffff);}record('mixed',(row%2?'straße':'ᾀΐi\u0307')+String.fromCharCode(...units)+'\ud800');}
const records={};for(const [name,group]of Object.entries(groups)){const data=Buffer.concat(group.chunks);fs.writeFileSync(path.join(folder,'node-'+name+'.bin'),data);records[name]={count:group.count,bytes:data.length,sha256:createHash('sha256').update(data).digest('hex')};}
const report={versions:process.versions,records};fs.writeFileSync(path.join(folder,'node-result.json'),JSON.stringify(report));console.log(JSON.stringify(report));
`

func TestRootUpperUnicode17ExhaustiveOfficialNodeDifferential(t *testing.T) {
	folder := os.Getenv("AIOS_GATEWAY_UPPER_EVIDENCE_DIR")
	if folder == "" {
		folder = t.TempDir()
	}
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", upperOracle, folder)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Upper Node oracle failed: %v: %s", err, output)
	}
	type record struct {
		Count  int    `json:"count"`
		Bytes  int    `json:"bytes"`
		SHA256 string `json:"sha256"`
	}
	var want struct {
		Versions map[string]string
		Records  map[string]record
	}
	if err := json.Unmarshal(output, &want); err != nil {
		t.Fatalf("Invalid Upper oracle reply: %v: %s", err, output)
	}
	if want.Versions["node"] != "24.16.0" || want.Versions["icu"] != "78.3" || want.Versions["unicode"] != "17.0" {
		t.Fatal("Wrong official oracle baseline")
	}
	groups := map[string]*bytes.Buffer{}
	counts := map[string]int{}
	for _, name := range []string{"all", "contexts", "mixed", "surrogates"} {
		groups[name] = new(bytes.Buffer)
	}
	appendRecord := func(name, text string) {
		units := text16.Units(text16.RootUpper(text))
		data := make([]byte, 4+len(units)*2)
		binary.LittleEndian.PutUint32(data, uint32(len(units)))
		for i, unit := range units {
			binary.LittleEndian.PutUint16(data[4+i*2:], unit)
		}
		groups[name].Write(data)
		counts[name]++
	}
	for cp := rune(0); cp < 0x110000; cp++ {
		text := string(cp)
		if cp >= 0xd800 && cp <= 0xdfff {
			text = text16.FromUnits([]uint16{uint16(cp)})
		}
		appendRecord("all", text)
		if text16.IsCased(cp) || text16.IsCaseIgnorable(cp) || text16.RootUpper(text) != text {
			hi, lo := text16.FromUnits([]uint16{0xd800}), text16.FromUnits([]uint16{0xdc00})
			for _, input := range []string{text + "σ", "aσ" + text, "a" + text + "ß", "i\u0307" + text + "ı", hi + text + lo, "ᾀ" + text + "ΐ", text + "\u0345\u0307", "a\u0897" + text + "Σ"} {
				appendRecord("contexts", input)
			}
		}
	}
	hi, lo := text16.FromUnits([]uint16{0xd800}), text16.FromUnits([]uint16{0xdc00})
	highDeseret, lowDeseret := text16.FromUnits([]uint16{0xd801}), text16.FromUnits([]uint16{0xdc28})
	for unit := 0xd800; unit <= 0xdfff; unit++ {
		text := text16.FromUnits([]uint16{uint16(unit)})
		for _, input := range []string{hi + text + lo, text + "aß", highDeseret + text + lowDeseret, "i\u0307" + text + "ς"} {
			appendRecord("surrogates", input)
		}
	}
	seed := uint32(0x9e3779b9)
	for row := 0; row < 16384; row++ {
		units := make([]uint16, 24)
		for i := range units {
			seed = seed*1664525 + 1013904223
			units[i] = uint16(seed)
		}
		prefix := "ᾀΐi\u0307"
		if row%2 != 0 {
			prefix = "straße"
		}
		appendRecord("mixed", prefix+text16.FromUnits(units)+hi)
	}
	if counts["all"] != 0x110000 || counts["surrogates"] != 8192 || counts["mixed"] != 16384 {
		t.Fatal("Exhaustive Upper corpus changed")
	}
	results := map[string]record{}
	for _, name := range []string{"all", "contexts", "mixed", "surrogates"} {
		actual := groups[name].Bytes()
		oracle, err := os.ReadFile(filepath.Join(folder, "node-"+name+".bin"))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(actual)
		got := record{Count: counts[name], Bytes: len(actual), SHA256: hex.EncodeToString(digest[:])}
		results[name] = got
		if err := os.WriteFile(filepath.Join(folder, "go-"+name+".bin"), actual, 0600); err != nil {
			t.Fatal(err)
		}
		if got != want.Records[name] || !bytes.Equal(actual, oracle) {
			t.Errorf("Full Upper %s mismatch: Go%+v Node%+v", name, got, want.Records[name])
		}
		t.Logf("Official Node %s ICU %s Unicode %s Upper %s: count=%d bytes=%d sha256=%s", want.Versions["node"], want.Versions["icu"], want.Versions["unicode"], name, got.Count, got.Bytes, got.SHA256)
	}
	data, err := json.Marshal(results)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "go-result.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
