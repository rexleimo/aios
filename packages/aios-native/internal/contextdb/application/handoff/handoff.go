// Package handoff owns claim-once handoff packets shared by every client.
// Claim transitions are serialized by an exclusive-create file lock so that
// concurrent readers observe exactly one winner.
package handoff

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/filelock"
)

const (
	StatusOpen       = "open"
	StatusClaimed    = "claimed"
	StatusSuperseded = "superseded"
	lockTimeout      = 5 * time.Second
)

type Packet map[string]any

func str(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func list(v any) []string {
	out := []string{}
	switch items := v.(type) {
	case []any:
		for _, item := range items {
			if s := str(item); s != "" {
				out = append(out, s)
			}
		}
	case []string:
		for _, item := range items {
			if s := str(item); s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, item := range strings.Split(items, ",") {
			if s := str(item); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func sessionDir(root, session string) string {
	return filepath.Join(root, "sessions", str(session))
}

func packetPath(root, session string) string {
	return filepath.Join(sessionDir(root, session), "handoff.json")
}

func cleanCwd(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	if abs, err := filepath.Abs(cwd); err == nil {
		cwd = abs
	}
	return filepath.Clean(cwd)
}

func sameCwd(a, b string) bool {
	a, b = cleanCwd(a), cleanCwd(b)
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(a, b)
}

// Status returns the claim state, defaulting legacy packets without claim
// metadata to open.
func Status(p Packet) string {
	switch str(p["claimStatus"]) {
	case StatusClaimed:
		return StatusClaimed
	case StatusSuperseded:
		return StatusSuperseded
	default:
		return StatusOpen
	}
}

// Injectable reports whether a packet may be rendered into a session's context.
// Open packets are visible until claimed; claimed packets only render for the
// owning session in the matching workspace; superseded packets never render.
func Injectable(packet Packet, receivingSession, receivingCwd string) bool {
	switch Status(packet) {
	case StatusOpen:
		return true
	case StatusClaimed:
		owner := str(packet["claimedBy"])
		return owner != "" && owner == str(receivingSession) && sameCwd(str(packet["receivingCwd"]), receivingCwd)
	default:
		return false
	}
}

// Normalize fills stable claim metadata while preserving existing packet fields.
func Normalize(input Packet, session, now string) Packet {
	out := Packet{}
	for k, v := range input {
		out[k] = v
	}
	from := str(out["fromSessionId"])
	if from == "" {
		from = str(session)
	}
	if from == "" {
		if nested, ok := out["fromAgent"].(map[string]any); ok {
			from = str(nested["sessionId"])
		}
	}
	if from != "" && str(out["fromSessionId"]) == "" {
		out["fromSessionId"] = from
	}
	if status := str(out["claimStatus"]); status == "" {
		out["claimStatus"] = StatusOpen
	}
	if _, ok := out["nextActions"]; !ok {
		out["nextActions"] = []string{}
	}
	if _, ok := out["blockers"]; !ok {
		out["blockers"] = []string{}
	}
	if _, ok := out["touchedFiles"]; !ok {
		out["touchedFiles"] = []string{}
	}
	if _, ok := out["confidence"]; !ok {
		out["confidence"] = "medium"
	}
	if str(out["updatedAt"]) == "" {
		out["updatedAt"] = now
	}
	return out
}

// Write stores a handoff packet atomically under the session lock. New
// packets start open.
func Write(root, session string, input Packet) (Packet, error) {
	if str(session) == "" {
		return nil, fmt.Errorf("handoff write requires session id")
	}
	var packet Packet
	err := withLock(root, session, func() error {
		var writeErr error
		packet, writeErr = writeUnlocked(root, session, input)
		return writeErr
	})
	if err != nil {
		return nil, err
	}
	return packet, nil
}

func writeUnlocked(root, session string, input Packet) (Packet, error) {
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	packet := Normalize(input, session, now)
	if status := str(input["claimStatus"]); status == "" {
		packet["claimStatus"] = StatusOpen
	}
	file := packetPath(root, session)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(packet, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".handoff-*.tmp")
	if err != nil {
		return nil, err
	}
	if _, err = tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, err
	}
	if err = tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	if err = os.Rename(tmp.Name(), file); err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	return packet, nil
}

// Read loads a packet without mutating claim state.
func Read(root, session string) (Packet, error) {
	raw, err := os.ReadFile(packetPath(root, session))
	if err != nil {
		return nil, err
	}
	packet := Packet{}
	if err = json.Unmarshal(raw, &packet); err != nil {
		return nil, err
	}
	return Normalize(packet, session, str(packet["updatedAt"])), nil
}

func reclaimStaleLock(lockPath string) bool {
	info, err := os.Stat(lockPath)
	if err != nil || info.IsDir() {
		return false
	}
	if time.Since(info.ModTime()) > lockTimeout {
		return os.Remove(lockPath) == nil
	}
	return false
}

func acquireLock(lockPath string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockTimeout)
	for {
		file, err := filelock.Create(lockPath)
		if err == nil {
			return file, nil
		}
		if !filelock.Busy(err) {
			return nil, err
		}
		if reclaimStaleLock(lockPath) {
			if file, retryErr := filelock.Create(lockPath); retryErr == nil {
				return file, nil
			}
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("handoff lock timeout: %s", lockPath)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func withLock(root, session string, fn func() error) error {
	lock := filepath.Join(sessionDir(root, session), ".handoff.lock")
	file, err := acquireLock(lock)
	if err != nil {
		return err
	}
	_ = file.Close()
	defer os.Remove(lock)
	return fn()
}

// Claim atomically transitions one open handoff to claimed. Returning
// claimed=false means another session won or the packet was not open/match.
func Claim(root, session, receivingSession, receivingCwd string) (Packet, bool, error) {
	if str(session) == "" || str(receivingSession) == "" {
		return nil, false, fmt.Errorf("claim requires handoff session and receiving session")
	}
	var result Packet
	won := false
	err := withLock(root, session, func() error {
		packet, err := Read(root, session)
		if err != nil {
			return err
		}
		if Status(packet) != StatusOpen {
			result = packet
			return nil
		}
		if !sameCwd(str(packet["receivingCwd"]), receivingCwd) {
			result = packet
			return nil
		}
		now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
		packet["claimStatus"] = StatusClaimed
		packet["claimedBy"] = str(receivingSession)
		packet["claimedAt"] = now
		packet["updatedAt"] = now
		if str(packet["receivingCwd"]) == "" && cleanCwd(receivingCwd) != "" {
			packet["receivingCwd"] = cleanCwd(receivingCwd)
		}
		if _, err := writeUnlocked(root, session, packet); err != nil {
			return err
		}
		result = packet
		won = true
		return nil
	})
	return result, won, err
}

// Supersede marks a previously claimed/open handoff as superseded.
func Supersede(root, session, bySession string) (Packet, error) {
	var result Packet
	err := withLock(root, session, func() error {
		packet, err := Read(root, session)
		if err != nil {
			return err
		}
		now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
		packet["claimStatus"] = StatusSuperseded
		packet["supersededBy"] = str(bySession)
		packet["supersededAt"] = now
		packet["updatedAt"] = now
		packet, err = writeUnlocked(root, session, packet)
		if err != nil {
			return err
		}
		result = packet
		return nil
	})
	return result, err
}

type candidate struct {
	session string
	updated string
}

func latestOpenCandidates(root, excludeSession, receivingCwd string) ([]candidate, error) {
	entries, err := os.ReadDir(filepath.Join(root, "sessions"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := []candidate{}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == str(excludeSession) {
			continue
		}
		packet, err := Read(root, entry.Name())
		if err != nil || Status(packet) != StatusOpen || !sameCwd(str(packet["receivingCwd"]), receivingCwd) {
			continue
		}
		out = append(out, candidate{session: entry.Name(), updated: str(packet["updatedAt"])})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].updated == out[j].updated {
			return out[i].session > out[j].session
		}
		return out[i].updated > out[j].updated
	})
	return out, nil
}

// ClaimLatest claims the newest open handoff matching the receiving cwd.
func ClaimLatest(root, receivingSession, receivingCwd string) (Packet, bool, error) {
	candidates, err := latestOpenCandidates(root, receivingSession, receivingCwd)
	if err != nil {
		return nil, false, err
	}
	for _, item := range candidates {
		packet, won, err := Claim(root, item.session, receivingSession, receivingCwd)
		if err != nil {
			return nil, false, err
		}
		if won {
			return packet, true, nil
		}
	}
	return nil, false, nil
}
