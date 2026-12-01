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

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

//go:embed source-data.json
var sourceData []byte

func facts() j.Value {
	value, err := j.Parse(sourceData)
	if err != nil {
		panic(err)
	}
	return value
}
func s(value j.Value) string { return text16.TrimSpace(j.Coalesce(value, j.Str("")).JSString()) }
func number(value j.Value) float64 {
	if value.Kind != j.Number || math.IsNaN(value.Num) || math.IsInf(value.Num, 0) {
		return 0
	}
	return value.Num
}
func count(value j.Value) float64 { return math.Max(0, math.Floor(number(value))) }
func truth(value j.Value) bool    { return value.Kind == j.Boolean && value.Bool }
func q(value string) string       { raw, _ := j.Stringify(j.Str(value), 0); return string(raw) }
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
	if math.Abs(value) >= 1e21 {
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
func value(input any) j.Value {
	switch v := input.(type) {
	case nil:
		return j.Value{Kind: j.Null}
	case j.Value:
		return v
	case string:
		return j.Str(v)
	case bool:
		return j.Bool(v)
	case int:
		return j.Num(float64(v))
	case float64:
		return j.Num(v)
	case []j.Value:
		return j.Arr(v...)
	case []string:
		out := j.Arr()
		for _, item := range v {
			out.Items = append(out.Items, j.Str(item))
		}
		return out
	}
	raw, err := text16.Marshal(input)
	if err != nil {
		panic(err)
	}
	out, err := j.Parse(raw)
	if err != nil {
		panic(err)
	}
	return out
}
func object(fields ...any) j.Value {
	out := j.Obj()
	for n := 0; n < len(fields); n += 2 {
		out.Set(fields[n].(string), value(fields[n+1]))
	}
	return out
}
func list(items ...j.Value) j.Value { return j.Arr(items...) }
func first(values ...j.Value) j.Value {
	for _, v := range values {
		if v.Truthy() {
			return v
		}
	}
	return j.Str("")
}
func increment(out *j.Value, key string, delta float64) {
	out.Set(key, j.Num(number(out.Get(key))+delta))
}
func unique(values j.Value) []string {
	seen := map[string]bool{}
	out := []string{}
	if values.Kind != j.Array {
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
func status(value j.Value) string {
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
	text = text16.TrimSpace(text)
	units := text16.Units(text)
	if len(units) <= limit {
		return text
	}
	return text16.FromUnits(units[:limit]) + "..."
}
func iso(now time.Time) string { return now.UTC().Format("2006-01-02T15:04:05.000Z") }
func compare(a, b string) int  { return collate.New(language.AmericanEnglish).CompareString(a, b) }
func sortedCounts(counts map[string]float64, key string) []j.Value {
	rows := []j.Value{}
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
func strictRecords(file string, optional bool) ([]j.Value, error) {
	raw, err := os.ReadFile(file)
	if optional && os.IsNotExist(err) {
		return []j.Value{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows := []j.Value{}
	for _, line := range strings.Split(text16.DecodeUTF8(raw), "\n") {
		line = text16.TrimSpace(line)
		if line == "" {
			continue
		}
		v, err := j.Parse([]byte(line))
		if err != nil {
			return nil, err
		}
		rows = append(rows, v)
	}
	return rows, nil
}
func readOptional(file string) (j.Value, error) {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return j.Value{Kind: j.Null}, nil
	}
	if err != nil {
		return j.Value{}, err
	}
	return j.Parse([]byte(text16.DecodeUTF8(raw)))
}
