package state

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func replayText(value j.Value) (string, error) {
	if !value.Truthy() {
		return "", nil
	}
	if err := value.CheckCoercion(); err != nil {
		return "", err
	}
	return text16.TrimSpace(value.JSString()), nil
}

func replayObject(value j.Value) j.Value {
	result := j.Obj()
	for _, key := range value.Keys() {
		result.Set(key, value.Get(key))
	}
	return result
}

func artifactSeed(value j.Value) (j.Value, error) {
	id, err := replayText(value.Get("jobId"))
	if err != nil || id == "" {
		return j.Value{}, err
	}
	status, err := replayText(value.Get("status"))
	if err != nil {
		return j.Value{}, err
	}
	if strings.EqualFold(status, "blocked") || strings.EqualFold(status, "needs-input") {
		return j.Value{}, nil
	}
	result := j.Obj()
	for _, key := range []string{"jobId", "jobType", "role", "executor", "executorLabel", "status"} {
		text, err := replayText(value.Get(key))
		if err != nil {
			return j.Value{}, err
		}
		if key == "jobId" && text == "" {
			return j.Value{}, nil
		}
		if key == "status" {
			if strings.EqualFold(text, "blocked") || strings.EqualFold(text, "needs-input") {
				return j.Value{}, nil
			}
			if text == "" {
				text = "completed"
			}
		}
		result.Set(key, j.Str(text))
	}
	deps := j.Arr()
	if values := value.Get("dependsOn"); values.Kind == j.Array {
		for _, item := range values.Items {
			text, err := replayText(item)
			if err != nil {
				return j.Value{}, err
			}
			if text != "" {
				deps.Items = append(deps.Items, j.Str(text))
			}
		}
	}
	result.Set("dependsOn", deps)
	for _, row := range []struct {
		key      string
		fallback j.Value
	}{
		{"inputSummary", j.Obj(j.Field("dependencyCount", j.Num(0)), j.Field("inputTypes", j.Arr()))},
		{"output", j.Obj(j.Field("outputType", j.Str("handoff")))},
	} {
		v := value.Get(row.key)
		if v.Kind == j.Object || v.Kind == j.Array {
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
func LoadReplayDocument(artifactDir, relativeDir string) (j.Value, error) {
	entries, err := os.ReadDir(artifactDir)
	if os.IsNotExist(err) {
		return j.Value{Kind: j.Null}, nil
	}
	if err != nil {
		return j.Value{}, err
	}
	names := []string{}
	for _, entry := range entries {
		name := strings.ToLower(text16.TrimSpace(entry.Name()))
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
			return j.Value{}, err
		}
		document, err := j.Parse(raw)
		if err != nil {
			return j.Value{}, err
		}
		blocked, seeds := j.Arr(), j.Arr()
		seen := map[string]bool{}
		jobs := document.Get("dispatchRun").Get("jobRuns")
		if jobs.Kind != j.Array {
			continue
		}
		for _, job := range jobs.Items {
			status, err := replayText(job.Get("status"))
			if err != nil {
				return j.Value{}, err
			}
			if strings.EqualFold(status, "blocked") || strings.EqualFold(status, "needs-input") {
				id, err := replayText(job.Get("jobId"))
				if err != nil {
					return j.Value{}, err
				}
				if id != "" && !seen[id] {
					blocked.Items = append(blocked.Items, j.Str(id))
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
				return j.Value{}, err
			}
			if seed.Kind != j.Undefined {
				seeds.Items = append(seeds.Items, seed)
			}
		}
		return j.Obj(j.Field("artifactPath", j.Str(filepath.ToSlash(filepath.Join(relativeDir, name)))), j.Field("blockedJobIds", blocked), j.Field("seedJobRuns", seeds)), nil
	}
	return j.Value{Kind: j.Null}, nil
}

// ApplyReplayDocument keeps open report fields and executor registry metadata.
// This projection never authorizes starting a process; GuardReplay owns that gate.
func ApplyReplayDocument(plan, replay j.Value) (j.Value, error) {
	blockedIDs, replayIDs, seedIDs := j.Arr(), j.Arr(), j.Arr()
	blocked := map[string]bool{}
	if values := replay.Get("blockedJobIds"); values.Kind == j.Array {
		for _, value := range values.Items {
			id, err := replayText(value)
			if err != nil {
				return j.Value{}, err
			}
			if id != "" {
				blockedIDs.Items = append(blockedIDs.Items, j.Str(id))
				blocked[id] = true
			}
		}
	}
	view := j.Obj(j.Field("enabled", j.Bool(false)))
	result := j.Obj(j.Field("dispatchPlan", plan), j.Field("replay", view))
	if len(blockedIDs.Items) == 0 {
		view.Set("reason", j.Str("no-blocked-jobs"))
		result.Set("replay", view)
		return result, nil
	}
	jobs, registry, details := j.Arr(), j.Arr(), j.Arr()
	current, executors := map[string]bool{}, map[string]bool{}
	if values := plan.Get("jobs"); values.Kind == j.Array {
		for _, job := range values.Items {
			id, err := replayText(job.Get("jobId"))
			if err != nil {
				return j.Value{}, err
			}
			if blocked[id] {
				jobs.Items = append(jobs.Items, job)
				replayIDs.Items = append(replayIDs.Items, job.Get("jobId"))
				current[id] = true
				name, err := replayText(job.Get("launchSpec").Get("executor"))
				if err != nil {
					return j.Value{}, err
				}
				if name != "" && !executors[name] {
					registry.Items = append(registry.Items, j.Str(name))
					executors[name] = true
				}
			}
		}
	}
	if len(jobs.Items) == 0 {
		view.Set("reason", j.Str("blocked-jobs-not-found-in-current-plan"))
		view.Set("blockedJobIds", blockedIDs)
		result.Set("replay", view)
		return result, nil
	}
	if values := plan.Get("executorDetails"); values.Kind == j.Array {
		for _, value := range values.Items {
			id, err := replayText(value.Get("id"))
			if err != nil {
				return j.Value{}, err
			}
			if executors[id] {
				details.Items = append(details.Items, value)
			}
		}
	}
	if len(details.Items) > 0 {
		registry = j.Arr()
		for _, value := range details.Items {
			registry.Items = append(registry.Items, value.Get("id"))
		}
	}
	seeds, queue := j.Arr(), j.Arr()
	for _, spec := range []struct {
		values j.Value
		seed   bool
	}{{replay.Get("seedJobRuns"), true}, {plan.Get("workItemQueue").Get("entries"), false}} {
		if spec.values.Kind != j.Array {
			continue
		}
		for _, value := range spec.values.Items {
			id, err := replayText(value.Get("jobId"))
			if err != nil {
				return j.Value{}, err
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
	if notes.Kind != j.Array {
		notes = j.Arr()
	}
	notes.Items = append(append([]j.Value{}, notes.Items...), j.Str(fmt.Sprintf("Retry-blocked replay from %s: jobs=%d, seedDeps=%d.", replay.Get("artifactPath").JSString(), len(jobs.Items), len(seeds.Items))))
	next.Set("notes", notes)
	next.Set("executorRegistry", registry)
	next.Set("executorDetails", details)
	workQueue := replayObject(plan.Get("workItemQueue"))
	workQueue.Set("enabled", j.Bool(len(queue.Items) > 0))
	workQueue.Set("entries", queue)
	next.Set("workItemQueue", workQueue)
	next.Set("jobs", jobs)
	next.Set("seedJobRuns", seeds)
	view = j.Obj(j.Field("enabled", j.Bool(true)), j.Field("artifactPath", replay.Get("artifactPath")), j.Field("blockedJobIds", blockedIDs), j.Field("replayJobIds", replayIDs), j.Field("seedJobIds", seedIDs))
	return j.Obj(j.Field("dispatchPlan", next), j.Field("replay", view)), nil
}
