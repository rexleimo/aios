package intent

import (
	"crypto/sha256"
	"encoding/json"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
)

type Request struct {
	Protocol registry.Protocol
	Client   string
	Session  string
	Body     map[string]any
}

type turnKey struct {
	protocol registry.Protocol
	client   string
	explicit bool
	digest   [sha256.Size]byte
}

func (r Request) opaque() bool {
	if r.Protocol != registry.Responses {
		return false
	}
	return r.Body["previous_response_id"] != nil && r.Body["previous_response_id"] != "" ||
		r.Body["conversation"] != nil && r.Body["conversation"] != ""
}

func (r Request) turn() (string, turnKey) {
	key := turnKey{protocol: r.Protocol, client: r.Client}
	if id := strings.TrimSpace(r.Session); id != "" && len(id) <= 256 {
		key.explicit, key.digest = true, sha256.Sum256([]byte(id))
	}
	items, _ := r.Body["messages"].([]any)
	if r.Protocol == registry.Responses {
		if text, ok := r.Body["input"].(string); ok {
			if !key.explicit && strings.TrimSpace(text) != "" {
				key.digest = historyDigest([]any{map[string]any{"role": "user", "content": text}})
			}
			return strings.TrimSpace(text), key
		}
		items, _ = r.Body["input"].([]any)
	}
	for i := len(items) - 1; i >= 0; i-- {
		current, _ := items[i].(map[string]any)
		text := userText(current)
		if text == "" {
			continue
		}
		if !key.explicit {
			key.digest = historyDigest(items[:i+1])
		}
		if i == len(items)-1 {
			return text, key
		}
		return "", key
	}
	return "", key
}

func historyDigest(items []any) [sha256.Size]byte {
	encoded, err := json.Marshal(items)
	if err != nil {
		return [sha256.Size]byte{}
	}
	return sha256.Sum256(encoded)
}

func userText(message map[string]any) string {
	if message["role"] != "user" {
		return ""
	}
	if text, ok := message["content"].(string); ok {
		return strings.TrimSpace(text)
	}
	var parts []string
	items, _ := message["content"].([]any)
	for _, item := range items {
		if text, ok := item.(string); ok {
			parts = append(parts, text)
			continue
		}
		block, _ := item.(map[string]any)
		switch block["type"] {
		case nil, "text", "input_text":
			if text, ok := block["text"].(string); ok {
				parts = append(parts, text)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}
