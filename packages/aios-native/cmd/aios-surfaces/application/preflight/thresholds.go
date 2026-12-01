package preflight

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var integerPrefix = regexp.MustCompile(`^[+-]?\d+`)
var floatPrefix = regexp.MustCompile(`^[+-]?(?:Infinity|(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)`)

func qualityReleaseThresholds(environment []string) (ReleaseOptions, error) {
	env := map[string]string{}
	for _, pair := range environment {
		if key, value, ok := strings.Cut(pair, "="); ok {
			env[key] = value
		}
	}
	selectValue := func(primary, alias string) string {
		if value, present := env[primary]; present {
			return value
		}
		return env[alias]
	}
	min := 8
	raw := text16.TrimSpace(selectValue("AIOS_RELEASE_GATE_MIN_SAMPLES", "AIOS_RELEASE_MIN_SAMPLES"))
	if raw != "" {
		value, err := strconv.ParseFloat(integerPrefix.FindString(raw), 64)
		if err != nil || math.IsInf(value, 0) || value <= 0 || value > float64(math.MaxInt) {
			return ReleaseOptions{}, fmt.Errorf("AIOS_RELEASE_GATE_MIN_SAMPLES must be a positive integer")
		}
		min = int(value)
	}
	parseRate := func(primary, alias string, fallback float64) (float64, error) {
		raw := text16.TrimSpace(selectValue(primary, alias))
		if raw == "" {
			return fallback, nil
		}
		value, err := strconv.ParseFloat(floatPrefix.FindString(raw), 64)
		if err != nil || math.IsNaN(value) || value < 0 || value > 1 {
			return 0, fmt.Errorf("%s must be a number between 0 and 1", primary)
		}
		return value, nil
	}
	failure, err := parseRate("AIOS_RELEASE_GATE_MAX_FAILURE_RATE", "AIOS_RELEASE_MAX_FAILURE_RATE", 0.2)
	if err != nil {
		return ReleaseOptions{}, err
	}
	fallback, err := parseRate("AIOS_RELEASE_GATE_MAX_FALLBACK_RATE", "AIOS_RELEASE_MAX_FALLBACK_RATE", 0.1)
	if err != nil {
		return ReleaseOptions{}, err
	}
	return ReleaseOptions{Strict: true, MinSamples: min, MaxFailureRate: &failure, MaxFallbackRate: &fallback}, nil
}
