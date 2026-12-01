package mcp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

var cardName = regexp.MustCompile(`^[a-z0-9]+-[a-z]+\.json$`)

func evidence(root string) map[string]j.Value {
	cards := map[string]j.Value{}
	base := filepath.Join(root, "docs/evidence/2026-11-05-mcp-landing")
	files, _ := os.ReadDir(base)
	for _, file := range files {
		if !cardName.MatchString(file.Name()) {
			continue
		}
		bytes, err := os.ReadFile(filepath.Join(base, file.Name()))
		if err != nil {
			continue
		}
		value, err := j.Parse(bytes)
		if err == nil {
			cards[strings.TrimSuffix(file.Name(), ".json")] = value
		}
	}
	return cards
}
func text(value j.Value) string {
	if !value.Truthy() {
		return ""
	}
	return value.JSString()
}
func landingStatus(landing j.Value, cards map[string]j.Value) (string, string) {
	if landing.Get("status").Text == "error" {
		reason := text(landing.Get("reason"))
		if reason == "" {
			reason = "config read failed"
		}
		return "landing-error", reason
	}
	if card, exists := cards[text(landing.Get("clientId"))+"-"+text(landing.Get("scope"))]; exists {
		status := text(card.Get("status"))
		if status == "" {
			status = "unverified"
		}
		if status == "verified" {
			return "landing-verified", ""
		}
		reason := text(card.Get("reason"))
		if reason == "" {
			reason = "evidence card says " + status
		}
		return "landing-unverified", reason
	}
	if !landing.Get("registered").Truthy() {
		return "landing-unregistered", "declaration table (CLIENT_MCP_TARGETS) has no such landing"
	}
	fields := landing.Get("unverifiedFields")
	if fields.Kind == j.Array && len(fields.Items) > 0 {
		names := []string{}
		for _, field := range fields.Items {
			names = append(names, field.JSString())
		}
		return "landing-unverified", "unverified fields: " + strings.Join(names, ", ")
	}
	return "landing-unverified", "no client evidence recorded yet"
}
func arrayOrEmpty(value j.Value) j.Value {
	if value.Kind == j.Array {
		return value
	}
	return j.Arr()
}
func inventory(payload j.Value, root string) ([]j.Value, map[string]any) {
	cards := evidence(root)
	rows := []j.Value{}
	summary := map[string]any{"landings": len(payload.Get("landings").Items), "writableLandings": 0, "servers": 0, "owned": 0, "external": 0, "conflict": 0, "keptDiffers": 0, "landingVerified": 0, "landingUnverified": 0, "landingError": 0, "landingUnregistered": 0}
	for _, landing := range payload.Get("landings").Items {
		token, reason := landingStatus(landing, cards)
		counter := map[string]string{"landing-verified": "landingVerified", "landing-unverified": "landingUnverified", "landing-error": "landingError", "landing-unregistered": "landingUnregistered"}[token]
		summary[counter] = summary[counter].(int) + 1
		writable := !(landing.Get("writable").Kind == j.Boolean && !landing.Get("writable").Bool)
		if writable {
			summary["writableLandings"] = summary["writableLandings"].(int) + 1
		}
		for _, server := range landing.Get("servers").Items {
			row := j.Obj(j.Field("id", j.Str(landing.Get("clientId").JSString()+"/"+landing.Get("scope").JSString()+"/"+server.Get("name").JSString())))
			for _, key := range []string{"name", "fingerprint"} {
				row.Set(key, j.Str(text(server.Get(key))))
			}
			for _, key := range []string{"clientId", "scope", "file", "format", "entryPath", "note", "ledgerCorrupt"} {
				row.Set(key, j.Str(text(landing.Get(key))))
			}
			ownership := text(server.Get("ownership"))
			if ownership == "" {
				ownership = "unknown"
			}
			row.Set("ownership", j.Str(ownership))
			row.Set("writable", j.Bool(writable))
			for _, key := range []string{"fields", "envKeys"} {
				row.Set(key, arrayOrEmpty(server.Get(key)))
			}
			verified := server.Get("lastVerifiedAt")
			if verified.Kind == j.Undefined {
				verified = j.Value{Kind: j.Null}
			}
			row.Set("lastVerifiedAt", verified)
			row.Set("bucketCreated", j.Bool(server.Get("bucketCreated").Bool))
			row.Set("status", j.Str(token))
			row.Set("statusReason", j.Str(reason))
			rows = append(rows, row)
			counter := map[string]string{"owned": "owned", "external": "external", "conflict": "conflict", "kept-differs": "keptDiffers"}[ownership]
			if counter != "" {
				summary[counter] = summary[counter].(int) + 1
			}
		}
	}
	summary["servers"] = len(rows)
	drift := payload.Get("counts").Get("drift")
	if drift.Kind != j.Array {
		drift = arrayOrEmpty(payload.Get("drift"))
	}
	summary["drift"] = drift
	return rows, summary
}
