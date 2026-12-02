package cli

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

type options map[string]any

func parse(args []string) (string, options) {
	command := "help"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	values := options{}
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "--") {
			continue
		}
		key := args[i][2:]
		if i+1 == len(args) || strings.HasPrefix(args[i+1], "--") || args[i+1] == "" {
			values[key] = true
		} else {
			i++
			values[key] = args[i]
		}
	}
	return command, values
}

func (o options) text(key string) string  { value, _ := o[key].(string); return value }
func (o options) enabled(key string) bool { return o[key] == true }

func (o options) required(key string) (string, error) {
	if value, ok := o[key].(string); ok {
		return value, nil
	}
	return "", errors.New("Missing required option --" + key)
}

func (o options) csv(key, separator string) []string {
	result := []string{}
	for _, value := range strings.Split(o.text(key), separator) {
		if value = strings.TrimSpace(value); value != "" {
			result = append(result, value)
		}
	}
	return result
}

func (o options) number(key string) (float64, bool) {
	value, ok := o[key].(string)
	if !ok {
		return 0, false
	}
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, true
	}
	if len(s) > 2 && s[0] == '0' && strings.ContainsRune("xXbBoO", rune(s[1])) {
		if n, err := strconv.ParseInt(s, 0, 64); err == nil {
			return float64(n), true
		}
	}
	number, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return number, !math.IsNaN(number) && !math.IsInf(number, 0)
}

func (o options) limit(key string, fallback float64) float64 {
	if value, ok := o.number(key); ok {
		return value
	}
	return fallback
}

func workspace(o options) (string, error) {
	if value, ok := o["workspace"].(string); ok {
		return filepath.Abs(value)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	candidate := cwd
	for i := 0; i < 4; i++ {
		_, configErr := os.Stat(filepath.Join(candidate, "config", "browser-profiles.json"))
		_, memoryErr := os.Stat(filepath.Join(candidate, "memory"))
		if configErr == nil && memoryErr == nil {
			return candidate, nil
		}
		candidate = filepath.Dir(candidate)
	}
	return cwd, nil
}

func project(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "__all" || strings.EqualFold(trimmed, "all") {
		return ""
	}
	return trimmed
}

func (o options) turn() contextdb.Record {
	result := contextdb.Record{}
	for flag, key := range map[string]string{
		"turn-id": "turnId", "parent-turn-id": "parentTurnId", "turn-type": "turnType",
		"environment": "environment", "hindsight-status": "hindsightStatus", "outcome": "outcome",
	} {
		if value, ok := o[flag].(string); ok {
			result[key] = value
		}
	}
	if _, ok := o["work-item-refs"].(string); ok {
		result["workItemRefs"] = o.csv("work-item-refs", ",")
	}
	if _, ok := o["next-state-refs"].(string); ok {
		result["nextStateRefs"] = o.csv("next-state-refs", ",")
	}
	return result
}
