package dispatch

import (
	"fmt"
	"math"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func array(v j.Value) []j.Value {
	if v.Kind == j.Array {
		return v.Items
	}
	return nil
}
func normalized(v j.Value) (string, error) {
	v = j.Coalesce(v, j.Str(""))
	if err := v.CheckCoercion(); err != nil {
		return "", err
	}
	return text16.TrimSpace(v.JSString()), nil
}
func normalizedStrings(v j.Value) (j.Value, error) {
	out := j.Arr()
	seen := map[string]bool{}
	for _, item := range array(v) {
		s, err := normalized(item)
		if err != nil {
			return out, err
		}
		if s != "" && !seen[s] {
			out.Items = append(out.Items, j.Str(s))
			seen[s] = true
		}
	}
	return out, nil
}
func spread(v j.Value) j.Value {
	result := j.Obj()
	for _, key := range v.Keys() {
		result.Set(key, v.Get(key))
	}
	return result
}

func EnrichRun(run, plan j.Value, stamp string) (j.Value, error) {
	if run.Nullish() || run.Kind != j.Object && run.Kind != j.Array {
		return j.First(run, j.Value{Kind: j.Null}), nil
	}
	refsByID := map[string]j.Value{}
	for _, job := range array(plan.Get("jobs")) {
		id, err := normalized(job.Get("jobId"))
		if err != nil {
			return j.Value{}, err
		}
		if id == "" {
			continue
		}
		refs, err := normalizedStrings(job.Get("launchSpec").Get("workItemRefs"))
		if err != nil {
			return j.Value{}, err
		}
		if len(refs.Items) > 0 {
			refsByID[id] = refs
		}
	}
	jobs := j.Arr()
	for _, job := range array(run.Get("jobRuns")) {
		if job.Nullish() || job.Kind != j.Object && job.Kind != j.Array {
			jobs.Items = append(jobs.Items, job)
			continue
		}
		id, err := normalized(job.Get("jobId"))
		if err != nil {
			return j.Value{}, err
		}
		if id == "" {
			jobs.Items = append(jobs.Items, spread(job))
			continue
		}
		workRefs, err := normalizedStrings(job.Get("workItemRefs"))
		if err != nil {
			return j.Value{}, err
		}
		if len(workRefs.Items) == 0 {
			workRefs = refsByID[id]
			if workRefs.Kind != j.Array {
				workRefs = j.Arr()
			}
		}
		turnID, err := normalized(job.Get("turnId"))
		if err != nil {
			return j.Value{}, err
		}
		attempt := float64(1)
		if n := job.Get("attempts"); n.Kind == j.Number && !math.IsNaN(n.Num) && !math.IsInf(n.Num, 0) && math.Floor(n.Num) > 0 {
			attempt = math.Floor(n.Num)
		}
		if turnID == "" {
			turnID = fmt.Sprintf("%s:%s:a%s", stamp, id, j.NumberString(attempt))
		}
		refs, err := normalizedStrings(job.Get("refs"))
		if err != nil {
			return j.Value{}, err
		}
		refs.Items = append(refs.Items, j.Str("env:orchestrate"))
		if stamp != "" {
			refs.Items = append(refs.Items, j.Str("dispatch:"+stamp))
		}
		refs.Items = append(refs.Items, j.Str("turn:"+turnID), j.Str("job:"+id))
		for _, ref := range workRefs.Items {
			refs.Items = append(refs.Items, j.Str("work-item:"+ref.Text))
		}
		refs, err = normalizedStrings(refs)
		if err != nil {
			return j.Value{}, err
		}
		job = spread(job)
		job.Set("turnId", j.Str(turnID))
		job.Set("workItemRefs", workRefs)
		job.Set("refs", refs)
		jobs.Items = append(jobs.Items, job)
	}
	run = spread(run)
	run.Set("jobRuns", jobs)
	return run, nil
}
