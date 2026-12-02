package status

import (
	"context"
	"errors"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// StreamPort is an explicit caller-owned watch channel. It carries presentation
// text and continuation decisions; no process or workflow authority crosses it.
type StreamPort interface {
	Open(context.Context, p.Value) error
	Frame(context.Context, string) (bool, error)
	Close(context.Context) error
}

type StreamLoop struct{ Port StreamPort }

func (s StreamLoop) Watch(ctx context.Context, render Render, options p.Value) (exit int, returned error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if s.Port == nil {
		return 0, errors.New("canonical Team status stream binding unavailable")
	}
	if err := s.Port.Open(ctx, options); err != nil {
		return 0, err
	}
	defer func() {
		if err := s.Port.Close(context.WithoutCancel(ctx)); err != nil {
			if returned == nil {
				returned = err
			} else {
				returned = errors.Join(returned, err)
			}
		}
	}()
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		output, err := render(ctx)
		if err != nil {
			return 0, err
		}
		more, err := s.Port.Frame(ctx, output)
		if err != nil {
			return 0, err
		}
		if !more {
			return 0, nil
		}
	}
}
