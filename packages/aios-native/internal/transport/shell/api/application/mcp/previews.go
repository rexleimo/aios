package mcp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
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
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	raw[6] = (raw[6] & 15) | 64
	raw[8] = (raw[8] & 63) | 128
	id := fmt.Sprintf("%x-%x-%x-%x-%x", raw[:4], raw[4:6], raw[6:8], raw[8:10], raw[10:])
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

func previewDigest(args, scope []string) string {
	normalized := []string{}
	for _, arg := range args {
		if arg != "--dry-run" {
			if len(normalized) > 0 && normalized[len(normalized)-1] == "--entry" {
				var entry any
				if err := json.Unmarshal([]byte(arg), &entry); err == nil {
					if raw, err := marshalCompact(entry); err == nil {
						arg = string(raw)
					}
				}
			}
			normalized = append(normalized, arg)
		}
	}
	if scope == nil {
		scope = []string{}
	}
	raw, _ := marshalCompact([]any{scope, normalized})
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func safePreview(result map[string]any) bool {
	if result == nil {
		return false
	}
	schema, _ := result["schema"].(string)
	command, _ := result["command"].(string)
	exitCode, exitOK := result["exitCode"].(float64)
	status, _ := result["status"].(string)
	classification, _ := result["classification"].(map[string]any)
	classStatus, _ := classification["status"].(string)
	rev, _ := result["revision"].(string)
	return schema == "mcp.action.v1" &&
		command == "add" &&
		boolField(result, "dryRun") &&
		exitOK && exitCode == 0 &&
		(status == "planned" || status == "unchanged") &&
		(classStatus == "absent" || classStatus == "owned") &&
		revisionPattern.MatchString(rev)
}
