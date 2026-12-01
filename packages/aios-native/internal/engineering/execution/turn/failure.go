package turn

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

func Failure(detail string) string {
	if detail == "" {
		return ""
	}
	first := text16.RootLower(detail)
	if category := failureFirst(first); category != "" {
		return category
	}
	return failureRest(first, first)
}

func failureFirst(value string) string {
	for _, row := range []struct {
		category string
		terms    []string
	}{
		{"timeout", []string{"timeout", "timed out"}},
		{"rate-limit", []string{"rate limit", "too many requests"}},
		{"auth", []string{"auth", "login"}},
		{"network", []string{"network", "enotfound", "econn"}},
	} {
		for _, term := range row.terms {
			if strings.Contains(value, term) {
				return row.category
			}
		}
	}
	return ""
}

func failureRest(first, channel string) string {
	for _, term := range []string{"model_not_found", "model not found", "invalid model", "unsupported model", "no available channel", "channel unavailable", "no_channel", "service_unavailable", "response was truncated", "engine is currently unavailable", "model is not available"} {
		if strings.Contains(channel, term) {
			return "channel-unavailable"
		}
	}
	for _, term := range []string{"404 not found", "bad gateway", "service unavailable", "gateway time-out", "gateway timeout", "socket hang up"} {
		if strings.Contains(channel, term) {
			return "network"
		}
	}
	if strings.Contains(first, "permission") || strings.Contains(first, "denied") {
		return "permission"
	}
	return "tool"
}
