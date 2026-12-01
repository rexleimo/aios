package schema

import (
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Skill struct {
	Key      string
	Name     any
	Document *text16.Object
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
			raw = text16.TrimSpace(raw)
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
			if value := text16.TrimSpace(item); value != "" {
				keywords = append(keywords, value)
			}
		}
	}
	document := text16.Ordered(text16.Field{Key: "name", Value: name}, text16.Field{Key: "file", Value: file}, text16.Field{Key: "keywords", Value: keywords}, text16.Field{Key: "taskTypes", Value: []string{}}, text16.Field{Key: "version", Value: version}, text16.Field{Key: "lastUsed", Value: nil}, text16.Field{Key: "source", Value: "skill"}, text16.Field{Key: "description", Value: description})
	return Skill{text16.RootLower(name), name, document}
}

func LegacySkill(raw any, filename, file string) (Skill, bool) {
	if raw == nil {
		return Skill{}, false
	}
	data := fields(raw)
	name := field(data, "name")
	if !text16.JSTruthy(name) {
		name = field(data, "skill_name")
	}
	if !text16.JSTruthy(name) {
		name = strings.Replace(filename, ".json", "", 1)
	}
	keywords := field(data, "trigger_keywords")
	if !text16.JSTruthy(keywords) {
		keywords = []any{}
	}
	version := field(data, "version")
	if !text16.JSTruthy(version) {
		version = "1.0.0"
	}
	taskTypes := field(data, "taskTypes")
	if _, ok := taskTypes.([]any); !ok {
		types, seen := []any{}, map[string]bool{}
		add := func(item any) {
			key := text16.JSString(item)
			if !seen[key] {
				seen[key] = true
				types = append(types, item)
			}
		}
		platforms := field(data, "platforms")
		if object, ok := platforms.(*text16.Object); ok {
			for _, key := range object.Keys() {
				add(key)
			}
		}
		if array, ok := platforms.([]any); ok {
			for index := range array {
				add(text16.JSString(index))
			}
		}
		if servers, ok := field(data, "mcp_servers").([]any); ok {
			for _, server := range servers {
				if server == nil {
					return Skill{}, false
				}
				id := field(fields(server), "id")
				if text16.JSTruthy(id) {
					add(id)
				}
			}
		}
		taskTypes = types
	}
	document := text16.Ordered(text16.Field{Key: "name", Value: name}, text16.Field{Key: "file", Value: file}, text16.Field{Key: "keywords", Value: keywords}, text16.Field{Key: "taskTypes", Value: taskTypes}, text16.Field{Key: "version", Value: version}, text16.Field{Key: "lastUsed", Value: nil}, text16.Field{Key: "source", Value: "legacy-json"})
	return Skill{text16.RootLower(text16.JSString(name)), name, document}, true
}
