package recall

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const EmbedderEnv = "AIOS_MEMO_EMBEDDER"
const HashLexicalEmbedder = "hash-lexical"

type Vector struct {
	Values   []float64
	Float32  bool
	Elements []any
}
type Embedder interface {
	EmbedText(context.Context, string) (Vector, error)
}
type HashLexical struct {
	Dims         int
	ICUDirectory string
}

func NewHashLexical(dims any, icuDirectory string) *HashLexical {
	n := text16.JSNumber(dims)
	if n == 0 || math.IsNaN(n) {
		n = 256
	}
	n = math.Min(4096, math.Max(16, math.Floor(n)))
	return &HashLexical{int(n), icuDirectory}
}
func ResolveEmbedder(raw, icuDirectory string) (Embedder, error) {
	value := text16.RootLower(text16.TrimSpace(raw))
	switch value {
	case "", "off", "none":
		return nil, nil
	case HashLexicalEmbedder:
		return NewHashLexical(256, icuDirectory), nil
	}
	return nil, fmt.Errorf("%s must be \"%s\" or unset (got \"%s\")", EmbedderEnv, HashLexicalEmbedder, value)
}
func (e *HashLexical) EmbedText(ctx context.Context, text string) (Vector, error) {
	u, err := icu.NewWithDirectory(e.ICUDirectory)
	if err != nil {
		return Vector{}, err
	}
	defer u.Close()
	x := &searcher{ctx: ctx, u: u}
	tokens := x.tokenize(text)
	if x.err != nil {
		return Vector{}, x.err
	}
	if err = u.Err(); err != nil {
		return Vector{}, err
	}
	elements := make([]float32, e.Dims)
	for _, token := range tokens {
		if err = ctx.Err(); err != nil {
			return Vector{}, err
		}
		digest := sha256.Sum256([]byte(text16.UTF8(token)))
		bucket := int(binary.BigEndian.Uint32(digest[:4])) % e.Dims
		sign := float32(-1)
		if digest[4]&1 == 0 {
			sign = 1
		}
		elements[bucket] += sign
	}
	norm := 0.0
	for _, element := range elements {
		norm += float64(element) * float64(element)
	}
	norm = math.Sqrt(norm)
	if norm > 0 {
		for i := range elements {
			elements[i] = float32(float64(elements[i]) / norm)
		}
	}
	output := Vector{Values: make([]float64, e.Dims), Float32: true}
	for i, element := range elements {
		output.Values[i] = float64(element)
	}
	return output, nil
}
func CosineSimilarity(a, b Vector) float64 {
	if len(a.Values) != len(b.Values) {
		return 0
	}
	dot := 0.0
	for i, value := range a.Values {
		dot += value * b.Values[i]
	}
	return dot
}

// CosineSource preserves the source's arithmetic error rather than coercing
// BigInt callback elements into ordinary numbers. Length mismatch still wins.
func CosineSource(a, b Vector) (float64, error) {
	if len(a.Values) != len(b.Values) {
		return 0, nil
	}
	dot := 0.0
	for index := range a.Values {
		left, right := any(a.Values[index]), any(b.Values[index])
		if a.Elements != nil {
			left = a.Elements[index]
		}
		if b.Elements != nil {
			right = b.Elements[index]
		}
		if _, big := left.(text16.BigInt); big {
			return 0, &text16.ValueError{Name: "TypeError", Message: "Cannot mix BigInt and other types, use explicit conversions"}
		}
		if _, big := right.(text16.BigInt); big {
			return 0, &text16.ValueError{Name: "TypeError", Message: "Cannot mix BigInt and other types, use explicit conversions"}
		}
		dot += text16.JSNumber(left) * text16.JSNumber(right)
	}
	return dot, nil
}
