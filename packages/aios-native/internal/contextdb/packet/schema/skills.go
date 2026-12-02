package schema

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

type Skill struct {
	Key      string
	Name     any
	Document contextdb.Record
}

var frontmatter = regexp.MustCompile(`(?s)^---\r?\n(.*?)\r?\n---`)
var frontKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var trigger = regexp.MustCompile(`(?i)\bTRIGGER:[\t\r\n\f ]*(.+)$`)

func MarkdownSkill(content, id, file string) Skill {
	data := map[string]string{}
	if found := frontmatter.FindStringSubmatch(content); found != nil {
		for _, line := range strings.Split(found[1], "\n") {
			key, raw, ok := strings.Cut(strings.TrimSuffix(line, "\r"), ":")
			if !ok || !frontKey.MatchString(key) {
				continue
			}
			raw = strings.TrimSpace(raw)
			if strings.ContainsAny(raw, "\r\n\u2028\u2029") {
				continue
			}
			if strings.HasPrefix(raw, "'") || strings.HasPrefix(raw, "\"") {
				raw = raw[1:]
			}
			if strings.HasSuffix(raw, "'") || strings.HasSuffix(raw, "\"") {
				raw = raw[:len(raw)-1]
			}
			data[key] = raw
		}
	}
	name, description, version := data["name"], data["description"], data["version"]
	if name == "" {
		name = id
	}
	if version == "" {
		version = "1.0.0"
	}
	keywords := []string{}
	if found := trigger.FindStringSubmatch(description); found != nil {
		for _, item := range strings.FieldsFunc(found[1], func(r rune) bool {
			for _, separator := range canonicalData.TriggerSeparators {
				if r == separator {
					return true
				}
			}
			return false
		}) {
			if value := strings.TrimSpace(item); value != "" {
				keywords = append(keywords, value)
			}
		}
	}
	document := contextdb.Record{
		"name":        name,
		"file":        file,
		"keywords":    keywords,
		"taskTypes":   []string{},
		"version":     version,
		"lastUsed":    nil,
		"source":      "skill",
		"description": description,
	}
	return Skill{strings.ToLower(name), name, document}
}

func LegacySkill(raw any, filename, file string) (Skill, bool) {
	if raw == nil {
		return Skill{}, false
	}
	data := fields(raw)
	name := field(data, "name")
	if !truthy(name) {
		name = field(data, "skill_name")
	}
	if !truthy(name) {
		name = strings.Replace(filename, ".json", "", 1)
	}
	keywords := field(data, "trigger_keywords")
	if !truthy(keywords) {
		keywords = []any{}
	}
	version := field(data, "version")
	if !truthy(version) {
		version = "1.0.0"
	}
	taskTypes := field(data, "taskTypes")
	if _, ok := taskTypes.([]any); !ok {
		types, seen := []any{}, map[string]bool{}
		add := func(item any) {
			key := asString(item)
			if !seen[key] {
				seen[key] = true
				types = append(types, item)
			}
		}
		platforms := field(data, "platforms")
		if object, ok := platforms.(map[string]any); ok {
			keys := make([]string, 0, len(object))
			for key := range object {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				add(key)
			}
		}
		if array, ok := platforms.([]any); ok {
			for index := range array {
				add(strconv.Itoa(index))
			}
		}
		if servers, ok := field(data, "mcp_servers").([]any); ok {
			for _, server := range servers {
				if server == nil {
					return Skill{}, false
				}
				id := field(fields(server), "id")
				if truthy(id) {
					add(id)
				}
			}
		}
		taskTypes = types
	}
	document := contextdb.Record{
		"name":      name,
		"file":      file,
		"keywords":  keywords,
		"taskTypes": taskTypes,
		"version":   version,
		"lastUsed":  nil,
		"source":    "legacy-json",
	}
	return Skill{strings.ToLower(asString(name)), name, document}, true
}
