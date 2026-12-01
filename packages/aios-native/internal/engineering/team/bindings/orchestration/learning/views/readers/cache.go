// Package readers preserves bounded HUD file observations and source cache rules.
package readers

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/hud"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type entry struct {
	signature string
	value     j.Value
	hits      int
}
type lane struct {
	entries map[string]*entry
	order   []string
}
type sessionIndex struct {
	at, mtime int64
	names     []string
}
type Cache struct {
	mu                        sync.Mutex
	json, checkpoint, quality lane
	sessions                  map[string]sessionIndex
	sessionOrder              []string
}

func (c *Cache) SessionNames(directory string, now time.Time) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	info, err := os.Stat(directory)
	if err != nil {
		return nil
	}
	key := strings.ReplaceAll(directory, "::", ":")
	cached, exists := c.sessions[key]
	if !exists || cached.mtime != info.ModTime().UnixMilli() || now.UnixMilli()-cached.at > 30000 {
		entries, _ := os.ReadDir(directory)
		names := []string{}
		for _, entry := range entries {
			if entry.IsDir() {
				if name := text16.TrimSpace(entry.Name()); name != "" {
					names = append(names, name)
				}
			}
		}
		comparator := collate.New(language.AmericanEnglish)
		sort.SliceStable(names, func(a, b int) bool { return comparator.CompareString(names[b], names[a]) < 0 })
		cached = sessionIndex{at: now.UnixMilli(), mtime: info.ModTime().UnixMilli(), names: names}
		if c.sessions == nil {
			c.sessions = map[string]sessionIndex{}
		}
		c.sessions[key] = cached
	}
	for n, item := range c.sessionOrder {
		if item == key {
			c.sessionOrder = append(c.sessionOrder[:n], c.sessionOrder[n+1:]...)
			break
		}
	}
	c.sessionOrder = append(c.sessionOrder, key)
	for len(c.sessionOrder) > 8 {
		delete(c.sessions, c.sessionOrder[0])
		c.sessionOrder = c.sessionOrder[1:]
	}
	return append([]string{}, cached.names...)
}
func (c *lane) drop(key string) {
	delete(c.entries, key)
	for n, item := range c.order {
		if item == key {
			c.order = append(c.order[:n], c.order[n+1:]...)
			break
		}
	}
}
func (c *lane) put(key string, value *entry, limit int) {
	if c.entries == nil {
		c.entries = map[string]*entry{}
	}
	c.drop(key)
	c.entries[key] = value
	c.order = append(c.order, key)
	for len(c.order) > limit {
		c.drop(c.order[0])
	}
}
func openSignature(file string) (*os.File, string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, "", err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, "", err
	}
	return f, fmt.Sprintf("%d:%d:%d", info.ModTime().UnixNano(), changeTime(f, info), info.Size()), nil
}
func (c *Cache) JSON(file string) j.Value {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := text16.TrimSpace(file)
	if key == "" {
		return j.Value{Kind: j.Null}
	}
	f, signature, err := openSignature(file)
	if err != nil {
		c.json.drop(key)
		return j.Value{Kind: j.Null}
	}
	defer f.Close()
	if cached := c.json.entries[key]; cached != nil && cached.signature == signature {
		if strings.EqualFold(filepath.Base(key), "meta.json") || cached.hits < 1 {
			cached.hits++
			c.json.put(key, cached, 64)
			return cached.value
		}
	}
	value := j.Value{Kind: j.Null}
	if raw, err := io.ReadAll(f); err == nil {
		if parsed, err := j.Parse([]byte(text16.DecodeUTF8(raw))); err == nil {
			value = parsed
		}
	}
	c.json.put(key, &entry{signature: signature, value: value}, 64)
	return value
}
func (c *Cache) Tail(file string, maxBytes int, quality bool) j.Value {
	c.mu.Lock()
	defer c.mu.Unlock()
	store := &c.checkpoint
	if quality {
		store = &c.quality
	}
	key := strings.ReplaceAll(file, "::", ":") + "::" + fmt.Sprint(maxBytes)
	f, signature, err := openSignature(file)
	if err != nil {
		store.drop(key)
		return j.Value{Kind: j.Null}
	}
	defer f.Close()
	if cached := store.entries[key]; cached != nil && cached.signature == signature {
		store.put(key, cached, 32)
		return cached.value
	}
	value := j.Value{Kind: j.Null}
	info, err := f.Stat()
	if err == nil && info.Size() > 0 {
		length := min(info.Size(), int64(maxBytes))
		start := info.Size() - length
		raw := make([]byte, int(length))
		_, err = f.ReadAt(raw, start)
		if err == nil || err == io.EOF {
			decoded := text16.DecodeUTF8(raw)
			if start > 0 {
				at := strings.Index(decoded, "\r\n")
				if at < 0 {
					at = strings.IndexByte(decoded, '\n')
				}
				if at < 0 {
					decoded = ""
				} else {
					decoded = decoded[at+1:]
				}
			}
			lines := strings.Split(decoded, "\n")
			for n := len(lines) - 1; n >= 0; n-- {
				line := text16.TrimSpace(lines[n])
				if line == "" {
					continue
				}
				parsed, err := j.Parse([]byte(line))
				if err != nil {
					continue
				}
				if quality {
					parsed = hud.QualityGate(parsed)
					if parsed.Nullish() {
						continue
					}
				}
				value = parsed
				break
			}
		}
	}
	store.put(key, &entry{signature: signature, value: value}, 32)
	return value
}
