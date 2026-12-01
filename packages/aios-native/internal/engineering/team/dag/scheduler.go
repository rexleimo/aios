package dag

import (
	"context"
	"fmt"
	"strings"
)

type Scheduler struct {
	Phases    PhasePort
	Snapshots SnapshotPort
}
type completion struct {
	id  string
	run Run
	err error
}

func (s Scheduler) execute(ctx context.Context, p Plan, j Job, deps []Run) (Run, error) {
	for _, r := range deps {
		if r.Status == "blocked" {
			return Blocked(j, deps, "Blocked by dependency"), nil
		}
	}
	if j.Type == "merge-gate" {
		return Merge(p, j, deps), nil
	}
	if j.Type != "phase" {
		return Blocked(j, deps, "Unsupported job type: "+j.Type), nil
	}
	var phase *Phase
	for n := range p.Phases {
		if j.PhaseID != nil && strings.TrimSpace(p.Phases[n].ID) == strings.TrimSpace(*j.PhaseID) {
			phase = &p.Phases[n]
			break
		}
	}
	if phase == nil {
		return Blocked(j, deps, "Unknown orchestration phase for job: "+j.ID), nil
	}
	if phase.Editable && s.Snapshots != nil {
		if err := s.Snapshots.Snapshot(ctx, j, *phase); err != nil {
			return Blocked(j, deps, "pre-mutation snapshot failed: "+err.Error()), nil
		}
	}
	if r, ok := AutoReview(p, j, deps); ok {
		return r, nil
	}
	if s.Phases == nil {
		return Run{}, fmt.Errorf("phase execution port unavailable")
	}
	return s.Phases.ExecutePhase(ctx, p, j, *phase, deps)
}
func (s Scheduler) Run(ctx context.Context, p Plan, d Dispatch, concurrency int) ([]Run, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	concurrency = max(1, concurrency)
	results := map[string]Run{}
	for _, r := range d.Seeds {
		if seed := NormalizeSeed(r); seed != nil {
			results[seed.ID] = *seed
		}
	}
	pending := map[string]Job{}
	order := []string{}
	for _, j := range d.Jobs {
		if _, ok := results[j.ID]; ok {
			continue
		}
		if _, ok := pending[j.ID]; !ok {
			order = append(order, j.ID)
		}
		pending[j.ID] = j
	}
	done := make(chan completion, max(1, len(pending)))
	running := 0
	var first error
	for len(pending) > 0 || running > 0 {
		started := false
		if first == nil && ctx.Err() == nil {
			for _, id := range order {
				if running >= concurrency {
					break
				}
				j, ok := pending[id]
				if !ok {
					continue
				}
				deps := []Run{}
				ready := true
				for _, dep := range j.Depends {
					r, ok := results[dep]
					if !ok {
						ready = false
						break
					}
					deps = append(deps, r)
				}
				if !ready {
					continue
				}
				delete(pending, id)
				running++
				started = true
				go func(j Job, deps []Run) {
					var r Run
					var err error
					defer func() {
						if v := recover(); v != nil {
							err = fmt.Errorf("phase callback panic: %v", v)
						}
						done <- completion{j.ID, r, err}
					}()
					r, err = s.execute(ctx, p, j, deps)
				}(j, deps)
			}
		}
		if running > 0 {
			c := <-done
			running--
			if c.err != nil {
				if first == nil {
					first = c.err
					cancel()
				}
			} else {
				results[c.id] = c.run
			}
			continue
		}
		if first != nil {
			break
		}
		if ctx.Err() != nil {
			first = ctx.Err()
			break
		}
		if !started {
			break
		}
	}
	// Drain is mandatory even when a callback rejects. No result authorizes replay.
	for running > 0 {
		c := <-done
		running--
		if first == nil && c.err != nil {
			first = c.err
		}
	}
	if first != nil {
		return nil, first
	}
	for _, j := range d.Jobs {
		if _, ok := results[j.ID]; ok {
			continue
		}
		deps := []Run{}
		for _, dep := range j.Depends {
			if r, ok := results[dep]; ok {
				deps = append(deps, r)
			}
		}
		results[j.ID] = Blocked(j, deps, "Unresolved job dependency cycle")
	}
	out := []Run{}
	for _, j := range d.Jobs {
		out = append(out, results[j.ID])
	}
	return out, nil
}
