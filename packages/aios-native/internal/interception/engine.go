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

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var errKindRequired = errors.New("interception request kind is required")

type Config struct {
	WorkspaceRoot string
	Thresholds    j.Value
	Now           func() time.Time
	Metrics       bool
}
type Engine struct {
	config Config
	limits j.Value
}

func New(config Config) *Engine {
	if config.Now == nil {
		config.Now = time.Now
	}
	return &Engine{config: config, limits: thresholds(config.Thresholds)}
}
func (e *Engine) Intercept(ctx context.Context, requestJSON []byte) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	v, err := j.Parse(requestJSON)
	if err != nil {
		return j.Value{}, err
	}
	r, err := normalize(v)
	if err != nil {
		return j.Value{}, err
	}
	out, err := normalizeOutput(r.payload)
	if err != nil {
		return j.Value{}, err
	}
	rawBytes := len(text16.UTF8(out.raw))
	minimum := e.limits.Get("minRawBytes")
	if err = minimum.CheckCoercion(); err != nil {
		return j.Value{}, err
	}
	shrink, err := Shrink(j.Str(out.raw), j.Num(out.exit), e.limits)
	if err != nil {
		return j.Value{}, err
	}
	var ref *rawRef
	if float64(rawBytes) >= e.limits.Get("minRawBytes").JSNumber() {
		workspace, err := e.workspace(r.cwd)
		if err != nil {
			return j.Value{}, err
		}
		ref, err = writeRef(workspace, r.session, j.Str(r.host), r.kind, source(r.kind), out.raw, out.command, out.tool, r.cwd, shrink.Get("strategy").Text, e.config.Now)
		if err != nil {
			return j.Value{}, err
		}
	}
	packet := buildPacket(r, out, shrink, ref, rawBytes)
	if e.config.Metrics {
		workspace, err := e.workspace(r.cwd)
		if err != nil {
			return j.Value{}, err
		}
		if err = writeMetrics(workspace, r.session, packet, r.kind, r.metadata, ref, e.config.Now); err != nil {
			return j.Value{}, err
		}
	}
	return packet, nil
}
func (e *Engine) workspace(cwd j.Value) (string, error) {
	if e.config.WorkspaceRoot != "" {
		return e.config.WorkspaceRoot, nil
	}
	if cwd.Kind != j.String {
		return "", fmt.Errorf("workspace path must be a string")
	}
	return cwd.Text, nil
}
func byteMetrics(raw, compact int, saved int, ratio float64, strategy string) j.Value {
	return j.Obj(j.Field("raw_bytes", j.Num(float64(raw))), j.Field("compact_bytes", j.Num(float64(compact))), j.Field("saved_bytes", j.Num(float64(saved))),
		j.Field("saving_ratio", j.Num(fixed4(ratio))), j.Field("raw_tokens_estimate", j.Num(math.Ceil(float64(raw)/4))),
		j.Field("compact_tokens_estimate", j.Num(math.Ceil(float64(compact)/4))), j.Field("strategy", j.Str(strategy)))
}

// Number.toFixed rounds the exact binary64 value. Rational arithmetic avoids a
// multiply-by-10000 rounding step that could turn a nearby value into a tie.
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
func buildPacket(r request, out output, shrink j.Value, ref *rawRef, rawBytes int) j.Value {
	refs, recall := j.Arr(), j.Arr()
	compact := len(text16.UTF8(j.First(shrink.Get("compactText"), shrink.Get("summary"), j.Str("")).JSString()))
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
	return j.Obj(j.Field("type", j.Str("aios.compact_packet")), j.Field("version", j.Num(1)), j.Field("source", j.Str(source(r.kind))),
		j.Field("host", j.Str(r.host)), j.Field("sessionId", j.Str(r.session)), j.Field("event_kind", j.First(m.Get("eventKind"), j.Str(event(r.kind)))),
		j.Field("client_id", j.First(m.Get("clientId"), j.Str(r.host))), j.Field("agent_id", j.First(m.Get("agentId"), j.Str(""))),
		j.Field("host_level", j.First(m.Get("hostLevel"), c.Get("targetLevel"), c.Get("effectiveLevel"), j.Str(""))),
		j.Field("mode", j.First(m.Get("mode"), j.Str(""))), j.Field("fallback_reason", j.First(m.Get("fallbackReason"), j.Str(""))),
		j.Field("uncontrolled", j.Bool(isTrue(m.Get("uncontrolled")))), j.Field("exit_code", j.Num(out.exit)), j.Field("summary", shrink.Get("summary")),
		j.Field("key_lines", shrink.Get("keyLines")), j.Field("errors", shrink.Get("errors")), j.Field("refs", refs),
		j.Field("metrics", byteMetrics(rawBytes, compact, saved, ratio, strategy)), j.Field("recall", recall),
		j.Field("safety", j.Obj(j.Field("redacted", j.Bool(false)), j.Field("requires_human", j.Bool(out.exit != 0)))))
}
func isTrue(v j.Value) bool { return v.Kind == j.Boolean && v.Bool }

// Transform is the stable JSON facade used by the native CLI.
func Transform(ctx context.Context, operation string, inputJSON []byte, workspaceRoot string) ([]byte, error) {
	v, err := j.Parse(inputJSON)
	if err != nil {
		return nil, err
	}
	config := Config{WorkspaceRoot: workspaceRoot, Thresholds: v.Get("thresholds"), Metrics: isTrue(v.Get("metrics").Get("enabled"))}
	if n := v.Get("now"); !n.Nullish() {
		t, err := time.Parse(time.RFC3339Nano, n.JSString())
		if err != nil {
			return nil, err
		}
		config.Now = func() time.Time { return t }
	}
	e := New(config)
	var result j.Value
	switch operation {
	case "tool-result":
		request := v.Get("request")
		if request.Kind == j.Undefined {
			request = j.Value{Kind: j.Null}
		}
		b, err := request.RawJSON()
		if err != nil {
			return nil, err
		}
		result, err = e.Intercept(ctx, b)
		if err != nil {
			return nil, err
		}
	case "tools-list":
		r := v.Get("result")
		if r.Kind == j.Undefined {
			r = j.Value{Kind: j.Null}
		}
		b, err := r.RawJSON()
		if err != nil {
			return nil, err
		}
		result, err = e.ToolsList(ctx, b, j.Coalesce(v.Get("sessionId"), j.Str("default")).JSString(), j.Coalesce(v.Get("host"), j.Str("unknown")).JSString())
		if err != nil {
			return nil, err
		}
	case "shrink":
		exit := v.Get("exitCode")
		if exit.Kind == j.Undefined {
			exit = j.Num(0)
		}
		result, err = Shrink(v.Get("raw"), exit, v.Get("thresholds"))
		if err != nil {
			return nil, err
		}
	case "observe-tool-call":
		text, err := observe(v.Get("result"))
		if err != nil {
			return nil, err
		}
		result = j.Str(text)
	case "mcp-response":
		return e.mcpResponse(ctx, v)
	default:
		return nil, fmt.Errorf("unsupported interception operation: %s", operation)
	}
	return j.Stringify(result, 0)
}
