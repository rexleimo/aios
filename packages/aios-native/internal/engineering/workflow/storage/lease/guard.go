// Package lease coordinates AIOS writers without making age a process identity.
package lease

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Owner struct {
	Nonce    string `json:"nonce"`
	PID      int    `json:"pid"`
	Identity string `json:"creationIdentity"`
}

func Token() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	raw[6] = raw[6]&15 | 64
	raw[8] = raw[8]&63 | 128
	s := hex.EncodeToString(raw[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
func Acquire(ctx context.Context, root string) (func() error, error) {
	return acquire(ctx, root, false)
}
func AcquireAuthority(ctx context.Context, root string) (func() error, error) {
	return acquire(ctx, root, true)
}

type guard struct {
	path, parent, identity string
	file                   *os.File
	info                   os.FileInfo
	owner                  string
	ownerInfo              os.FileInfo
	nonce                  string
}

func acquire(ctx context.Context, root string, authority bool) (release func() error, err error) {
	parents := []string{filepath.Join(root, ".aios", "planning")}
	if authority {
		parents = append(parents, filepath.Join(root, ".rex-harness"))
	}
	guards := []guard{}
	for _, parent := range parents {
		if err = os.MkdirAll(parent, 0700); err != nil {
			return nil, err
		}
		canonical, e := canonicalGuardParent(parent)
		if e != nil {
			return nil, fmt.Errorf("resolve workflow guard parent %s: %w", parent, e)
		}
		identity, e := ParentIdentity(canonical)
		if e != nil {
			return nil, fmt.Errorf("identify workflow guard parent %s: %w", canonical, e)
		}
		name := ".host.guard"
		if filepath.Base(parent) == ".rex-harness" {
			name = ".aios-host.guard"
		}
		guards = append(guards, guard{path: filepath.Join(canonical, name), parent: canonical, identity: identity})
	}
	sort.Slice(guards, func(i, k int) bool { return guards[i].identity < guards[k].identity })
	held := []guard{}
	release = func() error {
		var result error
		for i := len(held) - 1; i >= 0; i-- {
			g := held[i]
			if e := g.check(); e != nil {
				result = errors.Join(result, e)
			} else {
				raw, e := os.ReadFile(g.owner)
				var metadata struct {
					Nonce string `json:"nonce"`
				}
				if e == nil && json.Unmarshal(raw, &metadata) == nil && metadata.Nonce == g.nonce {
					current, e := os.Lstat(g.owner)
					if e == nil && g.ownerInfo != nil && os.SameFile(current, g.ownerInfo) {
						result = errors.Join(result, os.Remove(g.owner))
					}
				}
			}
			result = errors.Join(result, unlock(g.file), g.file.Close())
		}
		held = nil
		return result
	}
	cleanup := release
	defer func() {
		if err != nil {
			_ = cleanup()
		}
	}()
	identity, alive, e := Identity(os.Getpid())
	if e != nil || !alive {
		return nil, fmt.Errorf("writer process identity unavailable: %v", e)
	}
	for _, g := range guards {
		g.file, err = openGuard(g.path)
		if err != nil {
			return nil, fmt.Errorf("open workflow guard %s: %w", g.path, err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			locked, e := tryLock(g.file)
			if e != nil {
				g.file.Close()
				return nil, fmt.Errorf("lock workflow guard %s: %w", g.path, e)
			}
			if locked {
				break
			}
			if time.Now().After(deadline) {
				g.file.Close()
				return nil, &BusyError{}
			}
			select {
			case <-ctx.Done():
				g.file.Close()
				return nil, ctx.Err()
			case <-time.After(10 * time.Millisecond):
			}
		}
		g.info, err = g.file.Stat()
		if err != nil {
			_ = unlock(g.file)
			g.file.Close()
			return nil, err
		}
		g.owner = g.path + ".owner.json"
		g.nonce = Token()
		held = append(held, g)
		if err = g.check(); err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(struct {
			Schema int `json:"schemaVersion"`
			Owner
			Parent, AcquiredAt, Heartbeat string
		}{1, Owner{g.nonce, os.Getpid(), identity}, g.identity, time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano)})
		if err = os.WriteFile(g.owner, append(raw, '\n'), 0600); err != nil {
			return nil, err
		}
		g.ownerInfo, err = os.Lstat(g.owner)
		if err != nil {
			return nil, err
		}
		held[len(held)-1] = g
	}
	return release, nil
}
func (g guard) check() error {
	identity, err := ParentIdentity(g.parent)
	if err != nil {
		return err
	}
	current, err := os.Lstat(g.path)
	if err != nil {
		return err
	}
	if identity != g.identity || !current.Mode().IsRegular() || !os.SameFile(current, g.info) {
		return fmt.Errorf("workflow writer canonical guard identity changed")
	}
	return nil
}

// LegacyRex retains the source's distinct age-only compatibility protocol.
func LegacyRex(ctx context.Context, root string) (func() error, error) {
	target := filepath.Join(root, ".rex-harness", ".state.lock")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return nil, err
	}
	token := Token()
	deadline := time.Now().Add(5 * time.Second)
	for {
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			raw, _ := json.Marshal(map[string]any{"schemaVersion": 1, "kind": "aios.rex-state-lock.v1", "ownerToken": token, "pid": os.Getpid(), "acquiredAt": time.Now().UTC().Format("2006-01-02T15:04:05.000Z")})
			_, e := f.Write(append(raw, '\n'))
			if e == nil {
				e = f.Sync()
			}
			closeErr := f.Close()
			if e == nil {
				e = closeErr
			}
			if e != nil {
				_ = os.Remove(target)
				return nil, e
			}
			return func() error {
				raw, e := os.ReadFile(target)
				if errors.Is(e, os.ErrNotExist) {
					return nil
				}
				if e != nil {
					return e
				}
				var current map[string]any
				if e = json.Unmarshal(raw, &current); e != nil {
					return e
				}
				if current["ownerToken"] == token {
					return os.Remove(target)
				}
				return nil
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, e := os.Lstat(target)
		if e != nil {
			return nil, e
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid rex activation store lock: %s", target)
		}
		if time.Since(info.ModTime()) > 120*time.Second {
			if e = os.Remove(target); e != nil {
				return nil, e
			}
			continue
		}
		raw, _ := os.ReadFile(target)
		var prior map[string]any
		_ = json.Unmarshal(raw, &prior)
		if prior["pid"] == float64(os.Getpid()) || time.Now().After(deadline) {
			return nil, &BusyError{}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

type BusyError struct{}

func (*BusyError) Error() string { return "rex activation store is busy" }
func (*BusyError) Code() string  { return "AIOS_REX_STORE_BUSY" }
