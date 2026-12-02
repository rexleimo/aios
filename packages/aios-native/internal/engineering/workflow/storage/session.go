package storage

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
)

// PublicationIO is the closed host storage boundary. Journal publication is a
// durable payload/barrier write; PublishPlanImage installs its exact after-image.
// These operations neither select Rex state nor accept arbitrary output paths.
type PublicationIO interface {
	p.Store
	Raw() ([]byte, error)
	Write(p.Value) (p.Value, error)
	RootPath() string
	Path(...string) string
	Journal(string) (p.Value, error)
	SaveJournal(string, p.Value) error
	CheckPending() error
	CheckReplay(p.Value) error
	Publish(string, string, p.Value) (string, error)
	ReadArtifact(string) (p.Value, error)
	KeyedSnapshot(p.Value) p.Value
	PublishPlanImage(p.Value) error
	ReadDelivery(string) (p.Value, error)
	SaveDelivery(string, p.Value) (p.Value, error)
	ContextPath(string) string
	ReadContext(string) ([]byte, error)
	PublishContext(string, p.Value) error
}

var ErrSessionClosed = errors.New("workflow write session is closed")

// Session is valid only inside WithAuthority's callback. Closing waits for every
// in-flight storage call before releasing guards. No Store pointer is exported.
type Session struct {
	mu     sync.RWMutex
	store  *Store
	ctx    context.Context
	closed bool
}

func WithAuthority(ctx context.Context, store *Store, run func(context.Context, PublicationIO) error) (err error) {
	return withScope(ctx, store, true, run)
}
func WithPlanning(ctx context.Context, store *Store, run func(context.Context, PublicationIO) error) error {
	return withScope(ctx, store, false, run)
}
func withScope(ctx context.Context, store *Store, authority bool, run func(context.Context, PublicationIO) error) (err error) {
	acquire := lease.Acquire
	if authority {
		acquire = lease.AcquireAuthority
	}
	release, err := acquire(ctx, store.Root)
	if err != nil {
		return err
	}
	session := &Session{store: store, ctx: ctx}
	defer func() {
		session.mu.Lock()
		session.closed = true
		session.mu.Unlock()
		err = errors.Join(err, release())
	}()
	return run(ctx, session)
}
func (s *Session) check() error {
	if s.closed {
		return ErrSessionClosed
	}
	return s.ctx.Err()
}
func (s *Session) value(run func() (p.Value, error)) (p.Value, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.check(); err != nil {
		return p.Value{}, err
	}
	return run()
}
func (s *Session) effect(run func() error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.check(); err != nil {
		return err
	}
	return run()
}
func (s *Session) Read() p.Value {
	v, _ := s.value(func() (p.Value, error) { return s.store.Read(), nil })
	return v
}
func (s *Session) Raw() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	return s.store.Raw()
}
func (s *Session) RootPath() string            { return s.store.Root }
func (s *Session) Path(parts ...string) string { return s.store.Path(parts...) }
func (s *Session) WithWriter(ctx context.Context, run func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.RLock()
	err := s.check()
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return run()
}
func (s *Session) Write(v p.Value) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.Write(v) })
}
func (s *Session) Start(v p.Value) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.Start(v) })
}
func (s *Session) Open(v p.Value) (p.Value, bool, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.check(); err != nil {
		return p.Value{}, false, false, err
	}
	return s.store.Open(v)
}
func (s *Session) Status(status, note string, force bool) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.Status(status, note, force) })
}
func (s *Session) Task(id string, v p.Value) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.Task(id, v) })
}
func (s *Session) Evidence(kind, value string) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.Evidence(kind, value) })
}
func (s *Session) WriteReview(content string) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.WriteReview(content) })
}
func (s *Session) Journal(id string) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.Journal(id) })
}
func (s *Session) SaveJournal(id string, v p.Value) error {
	return s.effect(func() error { return s.store.SaveJournal(id, v) })
}
func (s *Session) CheckPending() error { return s.effect(s.store.CheckPending) }
func (s *Session) CheckReplay(v p.Value) error {
	return s.effect(func() error { return s.store.CheckReplay(v) })
}
func (s *Session) Publish(id, kind string, v p.Value) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.check(); err != nil {
		return "", err
	}
	return s.store.Publish(id, kind, v)
}
func (s *Session) ReadArtifact(id string) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.ReadArtifact(id) })
}
func (s *Session) KeyedSnapshot(v p.Value) p.Value {
	out, _ := s.value(func() (p.Value, error) { return s.store.KeyedSnapshot(v), nil })
	return out
}
func (s *Session) PublishPlanImage(v p.Value) error {
	return s.effect(func() error { return s.store.PublishPlanImage(v) })
}
func (s *Session) ReadDelivery(id string) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.ReadDelivery(id) })
}
func (s *Session) SaveDelivery(id string, v p.Value) (p.Value, error) {
	return s.value(func() (p.Value, error) { return s.store.SaveDelivery(id, v) })
}
func (s *Session) ContextPath(id string) string { return s.store.ContextPath(id) }
func (s *Session) ReadContext(id string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	return s.store.ReadContext(id)
}
func (s *Session) PublishContext(id string, v p.Value) error {
	return s.effect(func() error { return s.store.PublishContext(id, v) })
}

func (s *Store) RootPath() string { return s.Root }
func (s *Store) ContextPath(id string) string {
	name := regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(strings.TrimSpace(id), "-")
	name = strings.Trim(name, "-")
	if name == "" {
		name = "task"
	}
	return s.Path(".aios", "planning", "context-candidates", name+"-"+p.Hash([]byte(id))[:12]+".json")
}
func (s *Store) ReadContext(id string) ([]byte, error) { return os.ReadFile(s.ContextPath(id)) }
func (s *Store) PublishContext(id string, v p.Value) error {
	return Atomic(s.ContextPath(id), append(p.Bytes(v, 2), '\n'))
}

var _ PublicationIO = (*Session)(nil)
var _ PublicationIO = (*Store)(nil)
