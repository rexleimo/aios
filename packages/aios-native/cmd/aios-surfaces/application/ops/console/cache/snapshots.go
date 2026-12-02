package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const DefaultTTLMillis = 30000
const MaxStaleMillis = 3600000

type Files interface {
	Read(context.Context, string) ([]byte, error)
	Write(context.Context, string, []byte) error
	Clear(context.Context, string) error
}
type Store struct {
	Files     Files
	Clock     c.Clock
	TempDir   string
	refreshes refreshRegistry
}
type Snapshot struct {
	Payload   *v.Value
	AgeMillis float64
}

func (s *Store) now() float64 {
	now := time.Now()
	if s.Clock != nil {
		now = s.Clock.Now()
	}
	return float64(now.UnixMilli())
}
func (s *Store) Directory() string { return filepath.Join(s.TempDir, "aios-shell-cache") }
func (s *Store) File(key string) string {
	digest := sha256.Sum256([]byte(text16.UTF8(key)))
	return filepath.Join(s.Directory(), hex.EncodeToString(digest[:])[:32]+".json")
}
func (s *Store) Read(ctx context.Context, key string, ttl float64) *Snapshot {
	raw, err := s.Files.Read(ctx, s.File(key))
	if err != nil {
		return nil
	}
	entry, err := v.Parse(raw)
	if err != nil {
		return nil
	}
	stamp := entry.Get("at")
	if stamp == nil || stamp.Kind != v.Number {
		return nil
	}
	age := s.now() - stamp.Numeric
	if age < 0 || age > ttl {
		return nil
	}
	return &Snapshot{Payload: entry.Get("payload"), AgeMillis: age}
}
func (s *Store) Write(ctx context.Context, key string, payload *v.Value) bool {
	entry := v.NewObject(v.Field("at", v.NewNumber(s.now())), v.Field("payload", payload))
	raw, err := entry.Encode("", false)
	return err == nil && s.Files.Write(ctx, s.File(key), raw) == nil
}
func (s *Store) Clear(ctx context.Context) bool { return s.Files.Clear(ctx, s.Directory()) == nil }

type View struct {
	Payload   *v.Value
	Cached    bool
	AgeMillis float64
	Stale     bool
	Refresh   func() *Pending
}

func (view View) JSON() *v.Value {
	return v.NewObject(v.Field("payload", view.Payload), v.Field("cached", v.NewBool(view.Cached)), v.Field("ageMs", v.NewNumber(view.AgeMillis)), v.Field("stale", v.NewBool(view.Stale)))
}
func (s *Store) WithStale(ctx context.Context, key string, load Loader, ttl float64) View {
	view := View{Payload: &v.Value{Kind: v.Null}, Stale: true, Refresh: func() *Pending { return s.refresh(ctx, key, load) }}
	if hit := s.Read(ctx, key, MaxStaleMillis); hit != nil {
		view.Payload = hit.Payload
		view.Cached = true
		view.AgeMillis = hit.AgeMillis
		view.Stale = hit.AgeMillis > ttl
	}
	return view
}
func (s *Store) WithAsync(ctx context.Context, key string, load Loader, ttl float64) (View, error) {
	if hit := s.Read(ctx, key, ttl); hit != nil {
		return View{Payload: hit.Payload, Cached: true, AgeMillis: hit.AgeMillis}, nil
	}
	payload, err := load(ctx)
	if err != nil {
		return View{}, err
	}
	s.Write(ctx, key, payload)
	return View{Payload: payload}, nil
}
