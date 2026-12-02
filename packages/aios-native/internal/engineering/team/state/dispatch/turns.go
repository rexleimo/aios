package dispatch

import (
	"fmt"
	"math"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func array(v p.Value) []p.Value {
	if v.Kind == p.ArrayKind {
		return v.Items
	}
	return nil
}
func normalized(v p.Value) (string, error) {
	v = p.Coalesce(v, p.Str(""))
	return strings.TrimSpace(v.String()), nil
}
func normalizedStrings(v p.Value) (p.Value, error) {
	out := p.Arr()
	seen := map[string]bool{}
	for _, item := range array(v) {
		s, err := normalized(item)
		if err != nil {
			return out, err
		}
		if s != "" && !seen[s] {
			out.Items = append(out.Items, p.Str(s))
			seen[s] = true
		}
	}
	return out, nil
}
func spread(v p.Value) p.Value {
	result := p.Obj()
	for _, key := range v.Keys() {
		result.Set(key, v.Get(key))
	}
	return result
}

func EnrichRun(run, plan p.Value, stamp string) (p.Value, error) {
	if run.Nullish() || run.Kind != p.ObjectKind && run.Kind != p.ArrayKind {
		return p.First(run, p.Null()), nil
	}
	refsByID := map[string]p.Value{}
	for _, job := range array(plan.Get("jobs")) {
		id, err := normalized(job.Get("jobId"))
		if err != nil {
			return p.Value{}, err
		}
		if id == "" {
			continue
		}
		refs, err := normalizedStrings(job.Get("launchSpec").Get("workItemRefs"))
		if err != nil {
			return p.Value{}, err
		}
		if len(refs.Items) > 0 {
			refsByID[id] = refs
		}
	}
	jobs := p.Arr()
	for _, job := range array(run.Get("jobRuns")) {
		if job.Nullish() || job.Kind != p.ObjectKind && job.Kind != p.ArrayKind {
			jobs.Items = append(jobs.Items, job)
			continue
		}
		id, err := normalized(job.Get("jobId"))
		if err != nil {
			return p.Value{}, err
		}
		if id == "" {
			jobs.Items = append(jobs.Items, spread(job))
			continue
		}
		workRefs, err := normalizedStrings(job.Get("workItemRefs"))
		if err != nil {
			return p.Value{}, err
		}
		if len(workRefs.Items) == 0 {
			workRefs = refsByID[id]
			if workRefs.Kind != p.ArrayKind {
				workRefs = p.Arr()
			}
		}
		turnID, err := normalized(job.Get("turnId"))
		if err != nil {
			return p.Value{}, err
		}
		attempt := float64(1)
		if n := job.Get("attempts"); n.Kind == p.NumberKind && !math.IsNaN(n.Num) && !math.IsInf(n.Num, 0) && math.Floor(n.Num) > 0 {
			attempt = math.Floor(n.Num)
		}
		if turnID == "" {
			turnID = fmt.Sprintf("%s:%s:a%s", stamp, id, p.FormatNumber(attempt))
		}
		refs, err := normalizedStrings(job.Get("refs"))
		if err != nil {
			return p.Value{}, err
		}
		refs.Items = append(refs.Items, p.Str("env:orchestrate"))
		if stamp != "" {
			refs.Items = append(refs.Items, p.Str("dispatch:"+stamp))
		}
		refs.Items = append(refs.Items, p.Str("turn:"+turnID), p.Str("job:"+id))
		for _, ref := range workRefs.Items {
			refs.Items = append(refs.Items, p.Str("work-item:"+ref.Text))
		}
		refs, err = normalizedStrings(refs)
		if err != nil {
			return p.Value{}, err
		}
		job = spread(job)
		job.Set("turnId", p.Str(turnID))
		job.Set("workItemRefs", workRefs)
		job.Set("refs", refs)
		jobs.Items = append(jobs.Items, job)
	}
	run = spread(run)
	run.Set("jobRuns", jobs)
	return run, nil
}
