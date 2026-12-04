package intent

import (
	"crypto/sha256"
	"sync"
	"time"
)

const (
	maxTurns = 1024
	turnTTL  = 30 * time.Minute
)

type turnValue struct {
	sequence uint64
	expires  time.Time
	result   *Result
}

type turnCache struct {
	mu       sync.Mutex
	sequence uint64
	values   map[turnKey]turnValue
}

func (c *turnCache) begin(key turnKey) uint64 {
	if key.digest == ([sha256.Size]byte{}) {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil {
		c.values = make(map[turnKey]turnValue)
	}
	if _, exists := c.values[key]; !exists && len(c.values) >= maxTurns {
		oldest, sequence := key, c.sequence
		for candidate, value := range c.values {
			if value.sequence <= sequence {
				oldest, sequence = candidate, value.sequence
			}
		}
		delete(c.values, oldest)
	}
	c.sequence++
	c.values[key] = turnValue{sequence: c.sequence, expires: time.Now().Add(turnTTL)}
	return c.sequence
}

func (c *turnCache) remember(key turnKey, sequence uint64, result *Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if recent, ok := c.values[key]; ok && recent.sequence == sequence {
		recent.result = result
		c.values[key] = recent
	}
}

func (c *turnCache) get(key turnKey) *Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	if hit, ok := c.values[key]; ok {
		if time.Now().Before(hit.expires) {
			return hit.result
		}
		delete(c.values, key)
	}
	return nil
}
