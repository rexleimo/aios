// Package interception owns the native interception transformation and storage
// contracts. Transport and CLI lifecycle are deliberately owned by their hosts.
package interception

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

var errKindRequired = errors.New("interception request kind is required")

type Config struct {
	WorkspaceRoot string
	Thresholds    p.Value
	Now           func() time.Time
	Metrics       bool
}
type Engine struct {
	config Config
	limits p.Value
}

func New(config Config) *Engine {
	if config.Now == nil {
		config.Now = time.Now
	}
	return &Engine{config: config, limits: thresholds(config.Thresholds)}
}
func (e *Engine) Intercept(ctx context.Context, requestJSON []byte) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	v, err := p.Parse(requestJSON)
	if err != nil {
		return p.Value{}, err
	}
	r, err := normalize(v)
	if err != nil {
		return p.Value{}, err
	}
	out, err := normalizeOutput(r.payload)
	if err != nil {
		return p.Value{}, err
	}
	rawBytes := len(out.raw)
	shrink, err := Shrink(p.Str(out.raw), p.Num(out.exit), e.limits)
	if err != nil {
		return p.Value{}, err
	}
	var ref *rawRef
	if float64(rawBytes) >= e.limits.Get("minRawBytes").Number() {
		workspace, err := e.workspace(r.cwd)
		if err != nil {
			return p.Value{}, err
		}
		ref, err = writeRef(workspace, r.session, p.Str(r.host), r.kind, source(r.kind), out.raw, out.command, out.tool, r.cwd, shrink.Get("strategy").Text, e.config.Now)
		if err != nil {
			return p.Value{}, err
		}
	}
	packet := buildPacket(r, out, shrink, ref, rawBytes)
	if e.config.Metrics {
		workspace, err := e.workspace(r.cwd)
		if err != nil {
			return p.Value{}, err
		}
		if err = writeMetrics(workspace, r.session, packet, r.kind, r.metadata, ref, e.config.Now); err != nil {
			return p.Value{}, err
		}
	}
	return packet, nil
}
func (e *Engine) workspace(cwd p.Value) (string, error) {
	if e.config.WorkspaceRoot != "" {
		return e.config.WorkspaceRoot, nil
	}
	if cwd.Kind != p.StringKind {
		return "", fmt.Errorf("workspace path must be a string")
	}
	return cwd.Text, nil
}
func byteMetrics(raw, compact int, saved int, ratio float64, strategy string) p.Value {
	return p.Obj(p.Field("raw_bytes", p.Num(float64(raw))), p.Field("compact_bytes", p.Num(float64(compact))), p.Field("saved_bytes", p.Num(float64(saved))),
		p.Field("saving_ratio", p.Num(fixed4(ratio))), p.Field("raw_tokens_estimate", p.Num(math.Ceil(float64(raw)/4))),
		p.Field("compact_tokens_estimate", p.Num(math.Ceil(float64(compact)/4))), p.Field("strategy", p.Str(strategy)))
}

// fixed4 rounds to 4 decimal places using exact rational arithmetic.
func fixed4(n float64) float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return n
	}
	negative := n < 0
	if negative {
		n = -n
	}
	r := new(big.Rat).SetFloat64(n)
	r.Mul(r, big.NewRat(10000, 1))
	r.Add(r, big.NewRat(1, 2))
	i := new(big.Int).Quo(r.Num(), r.Denom())
	x, _ := new(big.Rat).SetFrac(i, big.NewInt(10000)).Float64()
	if negative {
		return -x
	}
	return x
}
func buildPacket(r request, out output, shrink p.Value, ref *rawRef, rawBytes int) p.Value {
	refs, recall := p.Arr(), p.Arr()
	compact := len(p.First(shrink.Get("compactText"), shrink.Get("summary"), p.Str("")).String())
	saved := 0
	strategy := "inline-small-output"
	if ref != nil {
		refs.Items = append(refs.Items, ref.pointer())
		recall = stringsValue([]string{"aios refs read " + ref.id, `aios refs grep "pattern" --ref ` + ref.id})
		saved = max(0, rawBytes-compact)
		strategy = shrink.Get("strategy").Text
	}
	ratio := 0.0
	if rawBytes > 0 {
		ratio = float64(saved) / float64(rawBytes)
	}
	m, c := r.metadata, r.capabilities
	return p.Obj(p.Field("type", p.Str("aios.compact_packet")), p.Field("version", p.Num(1)), p.Field("source", p.Str(source(r.kind))),
		p.Field("host", p.Str(r.host)), p.Field("sessionId", p.Str(r.session)), p.Field("event_kind", p.First(m.Get("eventKind"), p.Str(event(r.kind)))),
		p.Field("client_id", p.First(m.Get("clientId"), p.Str(r.host))), p.Field("agent_id", p.First(m.Get("agentId"), p.Str(""))),
		p.Field("host_level", p.First(m.Get("hostLevel"), c.Get("targetLevel"), c.Get("effectiveLevel"), p.Str(""))),
		p.Field("mode", p.First(m.Get("mode"), p.Str(""))), p.Field("fallback_reason", p.First(m.Get("fallbackReason"), p.Str(""))),
		p.Field("uncontrolled", p.Bool(isTrue(m.Get("uncontrolled")))), p.Field("exit_code", p.Num(out.exit)), p.Field("summary", shrink.Get("summary")),
		p.Field("key_lines", shrink.Get("keyLines")), p.Field("errors", shrink.Get("errors")), p.Field("refs", refs),
		p.Field("metrics", byteMetrics(rawBytes, compact, saved, ratio, strategy)), p.Field("recall", recall),
		p.Field("safety", p.Obj(p.Field("redacted", p.Bool(false)), p.Field("requires_human", p.Bool(out.exit != 0)))))
}
func isTrue(v p.Value) bool { return v.Kind == p.BoolKind && v.Bool }
