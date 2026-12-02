package cache

import (
	"context"
	"sync"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type Loader func(context.Context) (*v.Value, error)
type Pending struct {
	done    chan struct{}
	payload *v.Value
	err     error
}

func (p *Pending) Wait(ctx context.Context) (*v.Value, error) {
	select {
	case <-p.done:
		return p.payload, p.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (p *Pending) Done() <-chan struct{} { return p.done }

type refreshRegistry struct {
	mutex   sync.Mutex
	pending map[string]*Pending
}

func (s *Store) refresh(ctx context.Context, key string, load Loader) *Pending {
	s.refreshes.mutex.Lock()
	defer s.refreshes.mutex.Unlock()
	if s.refreshes.pending == nil {
		s.refreshes.pending = map[string]*Pending{}
	}
	if active := s.refreshes.pending[key]; active != nil {
		return active
	}
	pending := &Pending{done: make(chan struct{})}
	s.refreshes.pending[key] = pending
	go func() {
		payload, err := load(ctx)
		if err == nil {
			s.Write(ctx, key, payload)
		}
		s.refreshes.mutex.Lock()
		pending.payload, pending.err = payload, err
		delete(s.refreshes.pending, key)
		close(pending.done)
		s.refreshes.mutex.Unlock()
	}()
	return pending
}
