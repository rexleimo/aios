package parity

import (
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
)

func TestUnicodeMemoLexicalTokenization(t *testing.T) {
	cases := []struct {
		input string
		want  []string
	}{
		{"a.b-c _", []string{"a.b-c"}},
		{"CLIENT_ORDER order-service", []string{"client_order", "order-service"}},
		{"ΟΣ αβ", []string{"ος", "αβ"}},
		{"中文 中文 abc 数据库", []string{"中文", "abc", "数据库", "数据", "据库"}},
		{"中文统一召回搜索", []string{"中文统一召回搜索", "中文", "文统", "统一", "一召", "召回", "回搜", "搜索"}},
		{"", []string{}},
	}
	for _, tc := range cases {
		got, err := recall.TokenizeForMatch(tc.input)
		if err != nil {
			t.Fatalf("tokenize %q: %v", tc.input, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("tokenize %q: got %q want %q", tc.input, got, tc.want)
		}
	}
}
