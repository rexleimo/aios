package groupchat

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
)

// NormalizeConfigValue preserves Number.isFinite, floor and falsy defaults at the
// public JSON boundary; typed Go zero values remain constructor defaults.
func NormalizeConfigValue(source j.Value) j.Value {
	integer := func(key string, fallback, low, high float64) j.Value {
		n := fallback
		v := source.Get(key)
		if v.Kind == j.Number && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) {
			n = math.Floor(v.Num)
		}
		return j.Num(math.Max(low, math.Min(high, n)))
	}
	strategy := "blueprint-phases"
	if v := source.Get("speakerStrategy"); v.Kind == j.String && (v.Text == strategy || v.Text == "round-robin" || v.Text == "handoff-target") {
		strategy = v.Text
	}
	termination := "consensus"
	if v := source.Get("terminationCheck"); v.Kind == j.String && (v.Text == termination || v.Text == "max-rounds" || v.Text == "reviewer-ok") {
		termination = v.Text
	}
	timeout := 600000.0
	if v := source.Get("timeoutMs"); v.Kind == j.Number && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) && v.Num > 0 {
		timeout = math.Floor(v.Num)
	}
	session := "groupchat"
	if v := source.Get("sessionId"); v.Truthy() {
		session = text16.TrimSpace(v.JSString())
		if session == "" {
			session = "groupchat"
		}
	}
	return j.Obj(j.Field("maxRounds", integer("maxRounds", 10, 1, 50)), j.Field("concurrency", integer("concurrency", 3, 1, 20)), j.Field("speakerStrategy", j.Str(strategy)), j.Field("terminationCheck", j.Str(termination)), j.Field("timeoutMs", j.Num(timeout)), j.Field("sessionId", j.Str(session)))
}

func (c *Config) UnmarshalJSON(raw []byte) error {
	value, err := j.Parse(raw)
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
