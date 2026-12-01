package text16_test

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const unicodeOracle = `
const {createHash}=await import('node:crypto');
const versions=process.versions;
if(versions.unicode!=='17.0'||!versions.node.startsWith('24.')){
  console.log(JSON.stringify({blocked:'Node 24 with Unicode 17.0 required',versions}));
}else{
  const lower=createHash('sha256'),contexts=createHash('sha256');
  const properties=Buffer.alloc(0x110000);
  let contextCount=0;
  function record(hash,text){
    const data=Buffer.allocUnsafe(4+text.length*2);
    data.writeUInt32LE(text.length,0);
    for(let i=0;i<text.length;i++)data.writeUInt16LE(text.charCodeAt(i),4+i*2);
    hash.update(data);
  }
  function context(input){record(contexts,input.toLowerCase());contextCount++;}
  for(let cp=0;cp<0x110000;cp++){
    const text=String.fromCodePoint(cp),mapped=text.toLowerCase();
    record(lower,mapped);
    const cased=/\p{Cased}/u.test(text),ignore=/\p{Case_Ignorable}/u.test(text);
    properties[cp]=Number(/\p{L}/u.test(text))|Number(/\p{N}/u.test(text))<<1|
      Number(cased)<<2|Number(ignore)<<3|
      Number(/[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u.test(text))<<4;
    if(cased||ignore||mapped!==text){
      for(const input of [text+'Σ','AΣ'+text,'A'+text+'Σ','AΣ'+text+'A',
        'A'+text+'\u0345Σ','AΣ\u0345'+text,text+'Σ\u200d','AΣ'+text+'Σ'])context(input);
    }
  }
  for(const input of ['A\ud800Σ','AΣ\udc00','\ud800İ\udc00','\u1c8aΣ',
    'AΣ\u1c8a','AΣ\u{10d69}','İ\u0307\u0301','A'+'\u0345'.repeat(10000)+'Σ'])context(input);
  console.log(JSON.stringify({versions,codePoints:0x110000,propertyChecks:0x110000*5,contextCount,
    lowerHash:lower.digest('hex'),propertyHash:createHash('sha256').update(properties).digest('hex'),
    contextHash:contexts.digest('hex')}));
}`

func unitRecord(digest hash.Hash, value string) {
	units := text16.Units(value)
	data := make([]byte, 4+len(units)*2)
	binary.LittleEndian.PutUint32(data, uint32(len(units)))
	for i, unit := range units {
		binary.LittleEndian.PutUint16(data[4+i*2:], unit)
	}
	_, _ = digest.Write(data)
}

func TestUnicode17ExhaustiveNodeDifferential(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", unicodeOracle)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("BLOCKED: Unicode 17 Node oracle unavailable: %v: %s", err, output)
	}
	var want struct {
		Blocked                                  string
		Versions                                 map[string]string
		CodePoints, PropertyChecks, ContextCount int
		LowerHash, PropertyHash, ContextHash     string
	}
	if err := json.Unmarshal(output, &want); err != nil {
		t.Fatalf("invalid Unicode oracle output: %v: %s", err, output)
	}
	if want.Blocked != "" || want.Versions["unicode"] != "17.0" || !strings.HasPrefix(want.Versions["node"], "24.") {
		t.Fatalf("BLOCKED: Node 24/Unicode 17 baseline required: %s: %v", want.Blocked, want.Versions)
	}
	const count = 0x110000
	lower, contexts := sha256.New(), sha256.New()
	properties := make([]byte, count)
	contextCount := 0
	context := func(value string) {
		unitRecord(contexts, text16.RootLower(value))
		contextCount++
	}
	for cp := rune(0); cp < count; cp++ {
		text := string(cp)
		if cp >= 0xd800 && cp <= 0xdfff {
			text = text16.FromUnits([]uint16{uint16(cp)})
		}
		mapped := text16.RootLower(text)
		unitRecord(lower, mapped)
		predicates := []bool{text16.IsLetter(cp), text16.IsNumber(cp), text16.IsCased(cp), text16.IsCaseIgnorable(cp), text16.IsCJKScript(cp)}
		for bit, present := range predicates {
			if present {
				properties[cp] |= 1 << bit
			}
		}
		if predicates[2] || predicates[3] || mapped != text {
			for _, sample := range []string{text + "Σ", "AΣ" + text, "A" + text + "Σ", "AΣ" + text + "A",
				"A" + text + "\u0345Σ", "AΣ\u0345" + text, text + "Σ\u200d", "AΣ" + text + "Σ"} {
				context(sample)
			}
		}
	}
	hi, lo := text16.FromUnits([]uint16{0xd800}), text16.FromUnits([]uint16{0xdc00})
	for _, sample := range []string{"A" + hi + "Σ", "AΣ" + lo, hi + "İ" + lo, "\u1c8aΣ",
		"AΣ\u1c8a", "AΣ\U00010d69", "İ\u0307\u0301", "A" + strings.Repeat("\u0345", 10000) + "Σ"} {
		context(sample)
	}
	propertyHash := sha256.Sum256(properties)
	if want.CodePoints != count || want.PropertyChecks != count*5 || want.ContextCount != 57272 || contextCount != want.ContextCount {
		t.Fatalf("exhaustive corpus changed: codepoints=%d properties=%d contexts Node=%d Go=%d", want.CodePoints, want.PropertyChecks, want.ContextCount, contextCount)
	}
	for _, check := range []struct{ name, got, want string }{
		{"lower", hex.EncodeToString(lower.Sum(nil)), want.LowerHash},
		{"properties", hex.EncodeToString(propertyHash[:]), want.PropertyHash},
		{"contexts", hex.EncodeToString(contexts.Sum(nil)), want.ContextHash},
	} {
		if check.got != check.want {
			t.Errorf("full Unicode 17 %s digest: got %s want %s", check.name, check.got, check.want)
		}
	}
	t.Logf("Node %s ICU %s Unicode %s: codepoints=%d property_checks=%d contexts=%d; lower=%s properties=%s contexts=%s", want.Versions["node"], want.Versions["icu"], want.Versions["unicode"], count, count*5, contextCount, want.LowerHash, want.PropertyHash, want.ContextHash)
}
