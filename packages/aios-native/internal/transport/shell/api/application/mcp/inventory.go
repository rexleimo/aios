package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var cardName = regexp.MustCompile(`^[a-z0-9]+-[a-z]+\.json$`)

func evidence(root string) map[string]map[string]any {
	cards := map[string]map[string]any{}
	base := filepath.Join(root, "docs/evidence/2026-11-05-mcp-landing")
	files, _ := os.ReadDir(base)
	for _, file := range files {
		if !cardName.MatchString(file.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(base, file.Name()))
		if err != nil {
			continue
		}
		var value map[string]any
		if err := json.Unmarshal(raw, &value); err == nil && value != nil {
			cards[strings.TrimSuffix(file.Name(), ".json")] = value
		}
	}
	return cards
}

func text(value any) string {
	if !truthy(value) {
		return ""
	}
	return stringifyValue(value)
}

func landingStatus(landing map[string]any, cards map[string]map[string]any) (string, string) {
	if status, _ := landing["status"].(string); status == "error" {
		reason := text(landing["reason"])
		if reason == "" {
			reason = "config read failed"
		}
		return "landing-error", reason
	}
	if card, exists := cards[text(landing["clientId"])+"-"+text(landing["scope"])]; exists {
		status := text(card["status"])
		if status == "" {
			status = "unverified"
		}
		if status == "verified" {
			return "landing-verified", ""
		}
		reason := text(card["reason"])
		if reason == "" {
			reason = "evidence card says " + status
		}
		return "landing-unverified", reason
	}
	if !truthy(landing["registered"]) {
		return "landing-unregistered", "declaration table (CLIENT_MCP_TARGETS) has no such landing"
	}
	if fields, ok := landing["unverifiedFields"].([]any); ok && len(fields) > 0 {
		names := make([]string, 0, len(fields))
		for _, field := range fields {
			names = append(names, stringifyValue(field))
		}
		return "landing-unverified", "unverified fields: " + strings.Join(names, ", ")
	}
	return "landing-unverified", "no client evidence recorded yet"
}

func arrayOrEmpty(value any) []any {
	if items, ok := value.([]any); ok {
		return items
	}
	return []any{}
}

func inventory(payload map[string]any, root string) ([]map[string]any, map[string]any) {
	cards := evidence(root)
	landings := arrayOrEmpty(payload["landings"])
	rows := []map[string]any{}
	summary := map[string]any{
		"landings":            len(landings),
		"writableLandings":    0,
		"servers":             0,
		"owned":               0,
		"external":            0,
		"conflict":            0,
		"keptDiffers":         0,
		"landingVerified":     0,
		"landingUnverified":   0,
		"landingError":        0,
		"landingUnregistered": 0,
	}
	for _, rawLanding := range landings {
		landing, _ := rawLanding.(map[string]any)
		token, reason := landingStatus(landing, cards)
		counter := map[string]string{
			"landing-verified":     "landingVerified",
			"landing-unverified":   "landingUnverified",
			"landing-error":        "landingError",
			"landing-unregistered": "landingUnregistered",
		}[token]
		summary[counter] = summary[counter].(int) + 1
		writable := true
		if w, ok := landing["writable"].(bool); ok && !w {
			writable = false
		}
		if writable {
			summary["writableLandings"] = summary["writableLandings"].(int) + 1
		}
		for _, rawServer := range arrayOrEmpty(landing["servers"]) {
			server, _ := rawServer.(map[string]any)
			row := map[string]any{
				"id": stringifyValue(landing["clientId"]) + "/" + stringifyValue(landing["scope"]) + "/" + stringifyValue(server["name"]),
			}
			for _, key := range []string{"name", "fingerprint"} {
				row[key] = text(server[key])
			}
			for _, key := range []string{"clientId", "scope", "file", "format", "entryPath", "note", "ledgerCorrupt"} {
				row[key] = text(landing[key])
			}
			ownership := text(server["ownership"])
			if ownership == "" {
				ownership = "unknown"
			}
			row["ownership"] = ownership
			row["writable"] = writable
			for _, key := range []string{"fields", "envKeys"} {
				row[key] = arrayOrEmpty(server[key])
			}
			row["lastVerifiedAt"] = server["lastVerifiedAt"]
			row["bucketCreated"] = boolField(server, "bucketCreated")
			row["status"] = token
			row["statusReason"] = reason
			rows = append(rows, row)
			ownerCounter := map[string]string{"owned": "owned", "external": "external", "conflict": "conflict", "kept-differs": "keptDiffers"}[ownership]
			if ownerCounter != "" {
				summary[ownerCounter] = summary[ownerCounter].(int) + 1
			}
		}
	}
	summary["servers"] = len(rows)
	counts, _ := payload["counts"].(map[string]any)
	drift, ok := counts["drift"].([]any)
	if !ok {
		drift = arrayOrEmpty(payload["drift"])
	}
	summary["drift"] = drift
	return rows, summary
}
