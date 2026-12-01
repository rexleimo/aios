package icu

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestUnicodeAgainstNode(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	inputs := []string{"Hello CLIENT_ORDER 123.4", "中文数据库记忆统一召回", "日本語の文章カタカナ", "한국어 테스트", "İ I ΟΣ ΣΟ ΟΣΑ", "a\x00中文\x00b", "👩🏽‍💻𠮷野家😀 mémoire", "คำภาษาไทย", "", "a_b-c ²Ⅲ¼"}
	payload, _ := json.Marshal(inputs)
	command := exec.Command("node", "-e", `let s='';process.stdin.setEncoding('utf8');for await(const p of process.stdin)s+=p;const a=JSON.parse(s);const g=new Intl.Segmenter(undefined,{granularity:'word'});console.log(JSON.stringify({version:process.version,icu:process.versions.icu,locale:new Intl.Collator().resolvedOptions().locale,lower:a.map(x=>x.toLowerCase()),words:a.map(x=>[...g.segment(x)].filter(p=>p.isWordLike).map(p=>p.segment)),compare:a.map(x=>a.map(y=>Math.sign(x.localeCompare(y))))}));`)
	command.Stdin = strings.NewReader(string(payload))
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node oracle: %v: %s", err, raw)
	}
	var baseline struct {
		Version, ICU, Locale string
		Lower                []string
		Words                [][]string
		Compare              [][]int
	}
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	t.Logf("Node %s ICU %s locale %s; native ICU %s", baseline.Version, baseline.ICU, baseline.Locale, engine.Version())
	for i, input := range inputs {
		if got := engine.Lower(input); got != baseline.Lower[i] {
			t.Errorf("lower %q: %q want %q", input, got, baseline.Lower[i])
		}
		words, err := engine.Words(input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(words, baseline.Words[i]) {
			t.Errorf("words %q: %q want %q", input, words, baseline.Words[i])
		}
		for j, right := range inputs {
			if got := engine.Compare(input, right); got != baseline.Compare[i][j] {
				t.Errorf("compare %q %q: %d want %d", input, right, got, baseline.Compare[i][j])
			}
		}
	}
	if err := engine.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentIterators(t *testing.T) {
	var workers sync.WaitGroup
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			engine, err := New()
			if err != nil {
				t.Error(err)
				return
			}
			defer engine.Close()
			for j := 0; j < 50; j++ {
				words, err := engine.Words("中文\x00数据库")
				if err != nil || len(words) < 2 {
					t.Errorf("words=%q err=%v", words, err)
				}
				if engine.Lower("İ ΟΣ") != "i̇ ος" {
					t.Error("root lowercase mismatch")
				}
			}
		}()
	}
	workers.Wait()
}

func TestMissingExplicitLibraryDirectory(t *testing.T) {
	engine, err := NewWithDirectory(t.TempDir())
	if err == nil {
		engine.Close()
		t.Fatal("missing ICU must fail explicitly")
	}
	if !strings.Contains(err.Error(), "ICU") {
		t.Fatal(err)
	}
}
