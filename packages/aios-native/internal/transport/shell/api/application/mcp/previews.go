package mcp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type approval struct {
	ID, Digest, Revision string
	Expires              int64
}
type Previews struct {
	mu      sync.Mutex
	entries []approval
	Now     func() time.Time
	TTL     time.Duration
	Limit   int
}

func NewPreviews() *Previews { return &Previews{TTL: 5 * time.Minute, Limit: 256, Now: time.Now} }
func (p *Previews) issue(digest, revision string) (map[string]any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.Now().UnixMilli()
	kept := []approval{}
	for _, entry := range p.entries {
		if entry.Expires > now {
			kept = append(kept, entry)
		}
	}
	for len(kept) >= p.Limit {
		kept = kept[1:]
	}
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return nil, err
	}
	bytes[6] = (bytes[6] & 15) | 64
	bytes[8] = (bytes[8] & 63) | 128
	id := fmt.Sprintf("%x-%x-%x-%x-%x", bytes[:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:])
	entry := approval{id, digest, revision, now + p.TTL.Milliseconds()}
	p.entries = append(kept, entry)
	return map[string]any{"id": id, "expiresAt": entry.Expires}, nil
}
func (p *Previews) consume(id string) *approval {
	p.mu.Lock()
	defer p.mu.Unlock()
	for index, entry := range p.entries {
		if entry.ID == id {
			p.entries = append(p.entries[:index], p.entries[index+1:]...)
			if entry.Expires > p.Now().UnixMilli() {
				return &entry
			}
			break
		}
	}
	return nil
}
func (p *Previews) revoke(id string) { _ = p.consume(id) }
func canonical(value j.Value) j.Value {
	switch value.Kind {
	case j.Array:
		items := []j.Value{}
		for _, item := range value.Items {
			items = append(items, canonical(item))
		}
		return j.Arr(items...)
	case j.Object:
		keys := value.Keys()
		sort.Slice(keys, func(a, b int) bool { return slices.Compare(text16.Units(keys[a]), text16.Units(keys[b])) < 0 })
		result := j.Obj()
		for _, key := range keys {
			result.Set(key, canonical(value.Get(key)))
		}
		return result
	}
	return value
}
func previewDigest(args, context []string) string {
	normalized := []j.Value{}
	for _, arg := range args {
		if arg != "--dry-run" {
			if len(normalized) > 0 && normalized[len(normalized)-1].Text == "--entry" {
				entry, _ := j.Parse([]byte(arg))
				raw, _ := j.Stringify(canonical(entry), 0)
				arg = string(raw)
			}
			normalized = append(normalized, j.Str(arg))
		}
	}
	scope := []j.Value{}
	for _, value := range context {
		scope = append(scope, j.Str(value))
	}
	raw, _ := j.Stringify(j.Arr(j.Arr(scope...), j.Arr(normalized...)), 0)
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
func safePreview(result j.Value) bool {
	return result.Get("schema").Text == "mcp.action.v1" && result.Get("command").Text == "add" && result.Get("dryRun").Bool && result.Get("exitCode").Kind == j.Number && result.Get("exitCode").Num == 0 && (result.Get("status").Text == "planned" || result.Get("status").Text == "unchanged") && (result.Get("classification").Get("status").Text == "absent" || result.Get("classification").Get("status").Text == "owned") && revisionPattern.MatchString(result.Get("revision").Text)
}
