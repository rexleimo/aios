// Package learning reads canonical session observations for Team preparation.
// It produces advisory projections only; it writes no Memo, plan or Rex state.
package learning

import (
	_ "embed"
	"math"
	"math/big"
	"os"
	"sort"
	"strings"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

//go:embed source-data.json
var sourceData []byte

func facts() p.Value {
	value, err := p.Parse(sourceData)
	if err != nil {
		panic(err)
	}
	return value
}
func s(value p.Value) string { return strings.TrimSpace(p.Coalesce(value, p.Str("")).String()) }
func number(value p.Value) float64 {
	if value.Kind != p.NumberKind || math.IsNaN(value.Num) || math.IsInf(value.Num, 0) {
		return 0
	}
	return value.Num
}
func count(value p.Value) float64 { return math.Max(0, math.Floor(number(value))) }
func truth(value p.Value) bool    { return value.Kind == p.BoolKind && value.Bool }
func q(value string) string       { raw, _ := p.Stringify(p.Str(value), 0); return string(raw) }
func average(total, count float64) float64 {
	if count <= 0 {
		return 0
	}
	return total / count
}
func rounded(value float64, digits int) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	if math.Abs(value) >= 1e15 {
		return value
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	rat := new(big.Rat).SetFloat64(math.Abs(value))
	rat.Mul(rat, new(big.Rat).SetInt(scale))
	integer, remainder := new(big.Int), new(big.Int)
	integer.QuoRem(rat.Num(), rat.Denom(), remainder)
	if new(big.Int).Lsh(remainder, 1).Cmp(rat.Denom()) >= 0 {
		integer.Add(integer, big.NewInt(1))
	}
	out, _ := new(big.Rat).SetFrac(integer, scale).Float64()
	if math.Signbit(value) {
		out = -out
	}
	return out
}
func value(input any) p.Value {
	switch v := input.(type) {
	case nil:
		return p.Null()
	case p.Value:
		return v
	case string:
		return p.Str(v)
	case bool:
		return p.Bool(v)
	case int:
		return p.Num(float64(v))
	case float64:
		return p.Num(v)
	case []p.Value:
		return p.Arr(v...)
	case []string:
		out := p.Arr()
		for _, item := range v {
			out.Items = append(out.Items, p.Str(item))
		}
		return out
	}
	raw, err := p.MarshalJSONValue(input)
	if err != nil {
		panic(err)
	}
	out, err := p.Parse(raw)
	if err != nil {
		panic(err)
	}
	return out
}
func object(fields ...any) p.Value {
	out := p.Obj()
	for n := 0; n < len(fields); n += 2 {
		out.Set(fields[n].(string), value(fields[n+1]))
	}
	return out
}
func list(items ...p.Value) p.Value { return p.Arr(items...) }
func first(values ...p.Value) p.Value {
	for _, v := range values {
		if v.Truthy() {
			return v
		}
	}
	return p.Str("")
}
func increment(out *p.Value, key string, delta float64) {
	out.Set(key, p.Num(number(out.Get(key))+delta))
}
func unique(values p.Value) []string {
	seen := map[string]bool{}
	out := []string{}
	if values.Kind != p.ArrayKind {
		return out
	}
	for _, v := range values.Items {
		t := s(v)
		if t != "" && !seen[t] {
			out = append(out, t)
			seen[t] = true
		}
	}
	return out
}
func status(value p.Value) string {
	switch strings.ToLower(s(value)) {
	case "done", "completed", "simulated":
		return "done"
	case "running":
		return "running"
	case "blocked", "needs-input":
		return "blocked"
	default:
		return "queued"
	}
}
func clip(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "..."
}
func iso(now time.Time) string { return now.UTC().Format("2006-01-02T15:04:05.000Z") }
func compare(a, b string) int  { return collate.New(language.AmericanEnglish).CompareString(a, b) }
func sortedCounts(counts map[string]float64, key string) []p.Value {
	rows := []p.Value{}
	for name, n := range counts {
		rows = append(rows, object(key, name, "count", n))
	}
	sort.SliceStable(rows, func(a, b int) bool {
		left, right := number(rows[a].Get("count")), number(rows[b].Get("count"))
		if left != right {
			return left > right
		}
		return compare(s(rows[a].Get(key)), s(rows[b].Get(key))) < 0
	})
	return rows
}
func strictRecords(file string, optional bool) ([]p.Value, error) {
	raw, err := os.ReadFile(file)
	if optional && os.IsNotExist(err) {
		return []p.Value{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows := []p.Value{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		v, err := p.Parse([]byte(line))
		if err != nil {
			return nil, err
		}
		rows = append(rows, v)
	}
	return rows, nil
}
func readOptional(file string) (p.Value, error) {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return p.Null(), nil
	}
	if err != nil {
		return p.Value{}, err
	}
	return p.Parse(raw)
}
