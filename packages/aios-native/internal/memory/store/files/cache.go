package files

import (
	"reflect"
	"sync"
)

type ParseIssue struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}
type Raw struct {
	Events    []any        `json:"events"`
	Malformed []ParseIssue `json:"malformed"`
	Text      string       `json:"raw"`
}
type CacheStats struct {
	Hits       uint64 `json:"hits"`
	Misses     uint64 `json:"misses"`
	Evictions  uint64 `json:"evictions"`
	Size       int    `json:"size"`
	MaxEntries int    `json:"maxEntries"`
}
type cacheEntry struct {
	key       string
	signature any
	value     Raw
}
type Reader struct {
	mu                      sync.Mutex
	entries                 []cacheEntry
	hits, misses, evictions uint64
}

var DefaultReader = NewReader()

func NewReader() *Reader { return &Reader{entries: []cacheEntry{}} }
func (r *Reader) Stats() CacheStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return CacheStats{r.hits, r.misses, r.evictions, len(r.entries), 50}
}
func (r *Reader) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = []cacheEntry{}
	r.hits, r.misses, r.evictions = 0, 0, 0
}
func (r *Reader) lookup(key string, signature any) (Raw, bool) {
	for _, entry := range r.entries {
		if entry.key == key && reflect.DeepEqual(entry.signature, signature) {
			r.hits++
			return clone(entry.value), true
		}
	}
	return Raw{}, false
}
func (r *Reader) put(key string, signature any, value Raw) Raw {
	for i := range r.entries {
		if r.entries[i].key == key {
			r.entries[i] = cacheEntry{key, signature, value}
			r.misses++
			return clone(value)
		}
	}
	if len(r.entries) >= 50 {
		r.entries = r.entries[1:]
		r.evictions++
	}
	r.entries = append(r.entries, cacheEntry{key, signature, value})
	r.misses++
	return clone(value)
}
func clone(value Raw) Raw {
	out := Raw{Events: make([]any, len(value.Events)), Malformed: append([]ParseIssue{}, value.Malformed...), Text: value.Text}
	for i, item := range value.Events {
		out.Events[i] = cloneValue(item)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = cloneValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = cloneValue(val)
		}
		return out
	default:
		return v
	}
}

type ParseError struct {
	Code, Message, Path, ParseMessage string
	Line                              int
}

func (e *ParseError) Error() string { return e.Message }
