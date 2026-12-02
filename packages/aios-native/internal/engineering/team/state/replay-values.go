package state

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func replayText(value p.Value) (string, error) {
	if !value.Truthy() {
		return "", nil
	}
	return strings.TrimSpace(value.String()), nil
}

func replayObject(value p.Value) p.Value {
	result := p.Obj()
	for _, key := range value.Keys() {
		result.Set(key, value.Get(key))
	}
	return result
}

func artifactSeed(value p.Value) (p.Value, error) {
	id, err := replayText(value.Get("jobId"))
	if err != nil || id == "" {
		return p.Value{}, err
	}
	status, err := replayText(value.Get("status"))
	if err != nil {
		return p.Value{}, err
	}
	if strings.EqualFold(status, "blocked") || strings.EqualFold(status, "needs-input") {
		return p.Value{}, nil
	}
	result := p.Obj()
	for _, key := range []string{"jobId", "jobType", "role", "executor", "executorLabel", "status"} {
		text, err := replayText(value.Get(key))
		if err != nil {
			return p.Value{}, err
		}
		if key == "jobId" && text == "" {
			return p.Value{}, nil
		}
		if key == "status" {
			if strings.EqualFold(text, "blocked") || strings.EqualFold(text, "needs-input") {
				return p.Value{}, nil
			}
			if text == "" {
				text = "completed"
			}
		}
		result.Set(key, p.Str(text))
	}
	deps := p.Arr()
	if values := value.Get("dependsOn"); values.Kind == p.ArrayKind {
		for _, item := range values.Items {
			text, err := replayText(item)
			if err != nil {
				return p.Value{}, err
			}
			if text != "" {
				deps.Items = append(deps.Items, p.Str(text))
			}
		}
	}
	result.Set("dependsOn", deps)
	for _, row := range []struct {
		key      string
		fallback p.Value
	}{
		{"inputSummary", p.Obj(p.Field("dependencyCount", p.Num(0)), p.Field("inputTypes", p.Arr()))},
		{"output", p.Obj(p.Field("outputType", p.Str("handoff")))},
	} {
		v := value.Get(row.key)
		if v.Kind == p.ObjectKind || v.Kind == p.ArrayKind {
			v = replayObject(v)
		} else {
			v = row.fallback
		}
		result.Set(row.key, v)
	}
	return result, nil
}

// LoadReplayDocument preserves the artifact loader's projection, which differs
// from the scheduler's seed defaults. Stored output remains data, never a permit.
func LoadReplayDocument(artifactDir, relativeDir string) (p.Value, error) {
	entries, err := os.ReadDir(artifactDir)
	if os.IsNotExist(err) {
		return p.Null(), nil
	}
	if err != nil {
		return p.Value{}, err
	}
	names := []string{}
	for _, entry := range entries {
		name := strings.ToLower(strings.TrimSpace(entry.Name()))
		if !entry.IsDir() && strings.HasPrefix(name, "dispatch-run-") && strings.HasSuffix(name, ".json") {
			names = append(names, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(artifactDir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return p.Value{}, err
		}
		document, err := p.Parse(raw)
		if err != nil {
			return p.Value{}, err
		}
		blocked, seeds := p.Arr(), p.Arr()
		seen := map[string]bool{}
		jobs := document.Get("dispatchRun").Get("jobRuns")
		if jobs.Kind != p.ArrayKind {
			continue
		}
		for _, job := range jobs.Items {
			status, err := replayText(job.Get("status"))
			if err != nil {
				return p.Value{}, err
			}
			if strings.EqualFold(status, "blocked") || strings.EqualFold(status, "needs-input") {
				id, err := replayText(job.Get("jobId"))
				if err != nil {
					return p.Value{}, err
				}
				if id != "" && !seen[id] {
					blocked.Items = append(blocked.Items, p.Str(id))
					seen[id] = true
				}
			}
		}
		if len(blocked.Items) == 0 {
			continue
		}
		for _, job := range jobs.Items {
			seed, err := artifactSeed(job)
			if err != nil {
				return p.Value{}, err
			}
			if seed.Kind != p.Missing {
				seeds.Items = append(seeds.Items, seed)
			}
		}
		return p.Obj(p.Field("artifactPath", p.Str(filepath.ToSlash(filepath.Join(relativeDir, name)))), p.Field("blockedJobIds", blocked), p.Field("seedJobRuns", seeds)), nil
	}
	return p.Null(), nil
}

// ApplyReplayDocument keeps open report fields and executor registry metadata.
// This projection never authorizes starting a process; GuardReplay owns that gate.
func ApplyReplayDocument(plan, replay p.Value) (p.Value, error) {
	blockedIDs, replayIDs, seedIDs := p.Arr(), p.Arr(), p.Arr()
	blocked := map[string]bool{}
	if values := replay.Get("blockedJobIds"); values.Kind == p.ArrayKind {
		for _, value := range values.Items {
			id, err := replayText(value)
			if err != nil {
				return p.Value{}, err
			}
			if id != "" {
				blockedIDs.Items = append(blockedIDs.Items, p.Str(id))
				blocked[id] = true
			}
		}
	}
	view := p.Obj(p.Field("enabled", p.Bool(false)))
	result := p.Obj(p.Field("dispatchPlan", plan), p.Field("replay", view))
	if len(blockedIDs.Items) == 0 {
		view.Set("reason", p.Str("no-blocked-jobs"))
		result.Set("replay", view)
		return result, nil
	}
	jobs, registry, details := p.Arr(), p.Arr(), p.Arr()
	current, executors := map[string]bool{}, map[string]bool{}
	if values := plan.Get("jobs"); values.Kind == p.ArrayKind {
		for _, job := range values.Items {
			id, err := replayText(job.Get("jobId"))
			if err != nil {
				return p.Value{}, err
			}
			if blocked[id] {
				jobs.Items = append(jobs.Items, job)
				replayIDs.Items = append(replayIDs.Items, job.Get("jobId"))
				current[id] = true
				name, err := replayText(job.Get("launchSpec").Get("executor"))
				if err != nil {
					return p.Value{}, err
				}
				if name != "" && !executors[name] {
					registry.Items = append(registry.Items, p.Str(name))
					executors[name] = true
				}
			}
		}
	}
	if len(jobs.Items) == 0 {
		view.Set("reason", p.Str("blocked-jobs-not-found-in-current-plan"))
		view.Set("blockedJobIds", blockedIDs)
		result.Set("replay", view)
		return result, nil
	}
	if values := plan.Get("executorDetails"); values.Kind == p.ArrayKind {
		for _, value := range values.Items {
			id, err := replayText(value.Get("id"))
			if err != nil {
				return p.Value{}, err
			}
			if executors[id] {
				details.Items = append(details.Items, value)
			}
		}
	}
	if len(details.Items) > 0 {
		registry = p.Arr()
		for _, value := range details.Items {
			registry.Items = append(registry.Items, value.Get("id"))
		}
	}
	seeds, queue := p.Arr(), p.Arr()
	for _, spec := range []struct {
		values p.Value
		seed   bool
	}{{replay.Get("seedJobRuns"), true}, {plan.Get("workItemQueue").Get("entries"), false}} {
		if spec.values.Kind != p.ArrayKind {
			continue
		}
		for _, value := range spec.values.Items {
			id, err := replayText(value.Get("jobId"))
			if err != nil {
				return p.Value{}, err
			}
			if spec.seed && !current[id] {
				seeds.Items = append(seeds.Items, replayObject(value))
				seedIDs.Items = append(seedIDs.Items, value.Get("jobId"))
			} else if !spec.seed && current[id] {
				queue.Items = append(queue.Items, value)
			}
		}
	}
	next := replayObject(plan)
	notes := plan.Get("notes")
	if notes.Kind != p.ArrayKind {
		notes = p.Arr()
	}
	notes.Items = append(append([]p.Value{}, notes.Items...), p.Str(fmt.Sprintf("Retry-blocked replay from %s: jobs=%d, seedDeps=%d.", replay.Get("artifactPath").String(), len(jobs.Items), len(seeds.Items))))
	next.Set("notes", notes)
	next.Set("executorRegistry", registry)
	next.Set("executorDetails", details)
	workQueue := replayObject(plan.Get("workItemQueue"))
	workQueue.Set("enabled", p.Bool(len(queue.Items) > 0))
	workQueue.Set("entries", queue)
	next.Set("workItemQueue", workQueue)
	next.Set("jobs", jobs)
	next.Set("seedJobRuns", seeds)
	view = p.Obj(p.Field("enabled", p.Bool(true)), p.Field("artifactPath", replay.Get("artifactPath")), p.Field("blockedJobIds", blockedIDs), p.Field("replayJobIds", replayIDs), p.Field("seedJobIds", seedIDs))
	return p.Obj(p.Field("dispatchPlan", next), p.Field("replay", view)), nil
}
