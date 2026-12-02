package groupchat

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"math"
	"strings"
)

// NormalizeConfigValue preserves Number.isFinite, floor and falsy defaults at the
// public JSON boundary; typed Go zero values remain constructor defaults.
func NormalizeConfigValue(source p.Value) p.Value {
	integer := func(key string, fallback, low, high float64) p.Value {
		n := fallback
		v := source.Get(key)
		if v.Kind == p.NumberKind && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) {
			n = math.Floor(v.Num)
		}
		return p.Num(math.Max(low, math.Min(high, n)))
	}
	strategy := "blueprint-phases"
	if v := source.Get("speakerStrategy"); v.Kind == p.StringKind && (v.Text == strategy || v.Text == "round-robin" || v.Text == "handoff-target") {
		strategy = v.Text
	}
	termination := "consensus"
	if v := source.Get("terminationCheck"); v.Kind == p.StringKind && (v.Text == termination || v.Text == "max-rounds" || v.Text == "reviewer-ok") {
		termination = v.Text
	}
	timeout := 600000.0
	if v := source.Get("timeoutMs"); v.Kind == p.NumberKind && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) && v.Num > 0 {
		timeout = math.Floor(v.Num)
	}
	session := "groupchat"
	if v := source.Get("sessionId"); v.Truthy() {
		session = strings.TrimSpace(v.String())
		if session == "" {
			session = "groupchat"
		}
	}
	return p.Obj(p.Field("maxRounds", integer("maxRounds", 10, 1, 50)), p.Field("concurrency", integer("concurrency", 3, 1, 20)), p.Field("speakerStrategy", p.Str(strategy)), p.Field("terminationCheck", p.Str(termination)), p.Field("timeoutMs", p.Num(timeout)), p.Field("sessionId", p.Str(session)))
}

func (c *Config) UnmarshalJSON(raw []byte) error {
	value, err := p.Parse(raw)
	if err != nil {
		return err
	}
	v := NormalizeConfigValue(value)
	timeout := int64(math.MaxInt64)
	if n := v.Get("timeoutMs").Num; n < float64(math.MaxInt64) {
		timeout = int64(n)
	}
	*c = Config{MaxRounds: int(v.Get("maxRounds").Num), Concurrency: int(v.Get("concurrency").Num), TimeoutMS: timeout, Session: v.Get("sessionId").Text, SpeakerStrategy: v.Get("speakerStrategy").Text, TerminationCheck: v.Get("terminationCheck").Text, normalized: true}
	return nil
}
