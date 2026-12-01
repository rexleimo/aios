package dream

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const AutoEnv = "AIOS_AUTODREAM_AUTO"
const IdleMinutesEnv = "AIOS_AUTODREAM_IDLE_MINUTES"
const DefaultIdleMinutes = 30

type Gate struct {
	Enabled   bool   `json:"enabled"`
	ShouldRun bool   `json:"shouldRun"`
	Reason    string `json:"reason"`
}
type TriggerInput struct {
	Trigger string
	Now     *float64
	Clock   func() (float64, error)
}

func Enabled(s *store.Store) bool { return text16.TrimSpace(s.LookupEnv(AutoEnv)) == "1" }

var floatPrefix = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

func Evaluate(ctx context.Context, s *store.Store, input TriggerInput) Gate {
	gate, _ := EvaluateSource(ctx, s, input)
	return gate
}

func EvaluateSource(ctx context.Context, s *store.Store, input TriggerInput) (Gate, error) {
	if s == nil || !Enabled(s) {
		return Gate{Reason: "opt-in off (" + AutoEnv + " != 1)"}, nil
	}
	if input.Trigger == "session-close" {
		return Gate{true, true, "session-close trigger"}, nil
	}
	idle := float64(DefaultIdleMinutes)
	if prefix := floatPrefix.FindString(text16.TrimSpace(s.LookupEnv(IdleMinutesEnv))); prefix != "" {
		if value, err := strconv.ParseFloat(prefix, 64); err == nil && !math.IsInf(value, 0) && value > 0 {
			idle = value
		}
	}
	latest := ""
	if view, err := s.ReadEvents(ctx, store.ReadOptions{TolerateMalformed: true}); err == nil {
		for _, event := range view.Events {
			value := ""
			if text16.JSTruthy(event["ts"]) {
				value = text16.JSString(event["ts"])
			}
			if value > latest {
				latest = value
			}
		}
	}
	threshold := text16.JSString(idle)
	if latest == "" {
		return Gate{true, false, "no memo events; nothing to dream about yet (idle threshold " + threshold + "m)"}, nil
	}
	stamp, ok := dates.Parse(latest)
	age := math.NaN()
	now := float64(time.Now().UnixMilli())
	if input.Now != nil {
		now = *input.Now
	}
	if input.Clock != nil {
		value, err := input.Clock()
		if err != nil {
			return Gate{}, err
		}
		now = value
	}
	if ok {
		age = (now - float64(stamp.UnixMilli())) / 60000
	}
	rounded := math.Floor(age + 0.5)
	if math.IsNaN(age) || math.IsInf(age, 0) || age < idle {
		return Gate{true, false, "last memo event " + text16.JSString(math.Max(0, rounded)) + "m ago < " + threshold + "m idle threshold"}, nil
	}
	return Gate{true, true, "idle " + text16.JSString(rounded) + "m >= " + threshold + "m threshold"}, nil
}

type PreviewRequest struct {
	RootDir string   `json:"rootDir"`
	Mode    string   `json:"mode"`
	Spaces  []string `json:"spaces"`
}

// Preview returns the deterministic request. The existing dream owner executes it;
// scheduling, governance and its state machine do not move into Memo.
func Preview(s *store.Store) PreviewRequest {
	return PreviewRequest{s.WorkspaceRoot, "preview", []string{"default", "project_shared"}}
}
