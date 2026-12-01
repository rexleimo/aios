package maintenance

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type DoctorOptions struct {
	Storage          string
	RepairStaleLocks bool
}
type Check struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}
type Report struct {
	OK           bool       `json:"ok"`
	Storage      string     `json:"storage"`
	Checks       []Check    `json:"checks"`
	LockRecovery []Recovery `json:"lockRecovery"`
}

func Doctor(ctx context.Context, s *store.Store, options DoctorOptions) (Report, error) {
	storage, err := selected(s, options.Storage)
	if err != nil {
		return Report{}, err
	}
	out := Report{OK: true, Storage: storage, Checks: []Check{}, LockRecovery: []Recovery{}}
	add := func(id, status, detail string) {
		out.Checks = append(out.Checks, Check{id, status, detail})
		if status == "error" {
			out.OK = false
		}
	}
	config, err := s.ReadStorageConfig()
	if err != nil {
		add("config", "error", configError(config, err).Error())
	} else {
		add("config", "ok", "")
	}
	events, err := s.ReadEvents(ctx, store.ReadOptions{Storage: storage, TolerateMalformed: true})
	if err != nil {
		return out, err
	}
	id := "file-jsonl"
	if storage == "split" {
		id = "split-json"
	}
	if len(events.Malformed) > 0 {
		add(id, "error", fmt.Sprintf("%d malformed record(s)", len(events.Malformed)))
	} else {
		add(id, "ok", "")
	}
	derived, err := derivedCheck(ctx, s, storage, len(events.Events))
	if err != nil {
		add("derived-manifest", "error", err.Error())
	} else {
		add(derived.ID, derived.Status, derived.Detail)
	}
	if err = doctorLocks(ctx, s, options.RepairStaleLocks, &out, add); err != nil {
		add("storage-locks", "error", err.Error())
	}
	return out, nil
}

func derivedCheck(ctx context.Context, s *store.Store, storage string, count int) (Check, error) {
	dir := filepath.Join(s.MemoRoot, "derived", storage)
	raw, err := readText(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return Check{}, err
	}
	var manifest any
	if text16.TrimSpace(raw) != "" {
		if err = text16.Unmarshal([]byte(raw), &manifest); err != nil {
			return Check{}, fmt.Errorf("%s", value.JSONError([]byte(raw), err))
		}
	}
	docs := exists(filepath.Join(dir, "docs.jsonl"))
	result := Check{ID: "derived-manifest", Status: "error"}
	if !value.Truth(manifest) {
		result.Status, result.Detail = "warning", "derived docs have not been built"
	} else if !docs {
		result.Detail = "derived docs file is missing"
	} else {
		source, err := sourceDigest(ctx, s, storage)
		if err != nil {
			return Check{}, err
		}
		fields := value.Object(manifest)
		if value.Object(fields["source"])["digest"] != source.Digest {
			result.Detail = "derived docs are stale"
		} else if n, ok := fields["records"].(float64); !ok || n != float64(count) {
			result.Detail = "derived record count does not match canonical records"
		} else {
			result.Status = "ok"
		}
	}
	return result, nil
}

func doctorLocks(ctx context.Context, s *store.Store, repair bool, out *Report, add func(string, string, string)) error {
	if repair {
		observed, err := inspectLocks(ctx, s)
		if err != nil {
			return err
		}
		for _, lock := range observed.Locks {
			if !lock.Stale {
				continue
			}
			recovered, err := recoverStaleLock(ctx, s, lock.Name)
			if err != nil {
				recovered = Recovery{Name: lock.Name, Path: lock.Path, Status: "error", Reason: err.Error()}
			}
			out.LockRecovery = append(out.LockRecovery, recovered)
		}
		failed, recovered, skipped := []string{}, []string{}, []string{}
		for _, result := range out.LockRecovery {
			switch result.Status {
			case "error":
				failed = append(failed, result.Name+": "+result.Reason)
			case "recovered":
				recovered = append(recovered, result.Name)
			case "skipped":
				skipped = append(skipped, result.Name+": "+result.Reason)
			}
		}
		if len(failed) > 0 {
			add("storage-lock-repair", "error", strings.Join(failed, "; "))
		} else if len(recovered) > 0 {
			add("storage-lock-repair", "ok", "quarantined stale lock(s): "+strings.Join(recovered, ", "))
		} else if len(skipped) > 0 {
			add("storage-lock-repair", "warning", strings.Join(skipped, "; "))
		}
	}
	observed, err := inspectLocks(ctx, s)
	if err != nil {
		return err
	}
	stale, malformed := []string{}, []string{}
	for _, lock := range observed.Locks {
		if lock.Stale {
			stale = append(stale, lock.Path)
		}
		if lock.Malformed {
			malformed = append(malformed, lock.Path)
		}
	}
	if len(stale) > 0 {
		add("storage-locks", "warning", "stale lock(s) found; verify owner PIDs are gone before removing: "+strings.Join(stale, ", "))
	} else if len(malformed) > 0 {
		add("storage-locks", "warning", "lock metadata is unreadable; inspect manually before removing: "+strings.Join(malformed, ", "))
	} else {
		add("storage-locks", "ok", "")
	}
	return nil
}
