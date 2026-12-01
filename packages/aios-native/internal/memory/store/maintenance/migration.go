package maintenance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Migration struct {
	Events int    `json:"events"`
	Pinned int    `json:"pinned"`
	Source string `json:"source"`
}
type SwitchResult struct {
	Active   string    `json:"active"`
	Previous string    `json:"previous"`
	Migrated Migration `json:"migrated"`
	Manifest Manifest  `json:"manifest"`
}

func hasData(ctx context.Context, s *store.Store, storage string) (bool, error) {
	view, err := s.ReadEvents(ctx, store.ReadOptions{Storage: storage, TolerateMalformed: true})
	if err != nil {
		return false, err
	}
	if len(view.Events) > 0 {
		return true, nil
	}
	pins, err := s.ReadPinnedEntries(ctx, storage)
	if err != nil {
		return false, err
	}
	for _, p := range pins {
		if text16.TrimSpace(p.Content) != "" {
			return true, nil
		}
	}
	return false, nil
}
func Use(ctx context.Context, s *store.Store, target string) (SwitchResult, error) {
	storage, err := store.NormalizeStorage(target)
	if err != nil {
		return SwitchResult{}, err
	}
	active, err := selected(s, "")
	if err != nil {
		return SwitchResult{}, err
	}
	out := SwitchResult{Active: storage, Previous: active, Migrated: Migration{Source: "none"}}
	populated, err := hasData(ctx, s, storage)
	if err != nil {
		return out, err
	}
	if !populated {
		var events []store.Event
		var pins []store.PinnedEntry
		if active != storage {
			populated, err = hasData(ctx, s, active)
			if err != nil {
				return out, err
			}
		}
		if active != storage && populated {
			events, err = s.Collect(ctx, active, "")
			if err != nil {
				return out, err
			}
			pins, err = s.ReadPinnedEntries(ctx, active)
			out.Migrated.Source = active
		} else {
			events, pins, err = legacy(ctx, s, storage)
			out.Migrated.Source = "legacy"
		}
		if err != nil {
			return out, err
		}
		if err = sortEvents(s, events); err != nil {
			return out, err
		}
		if err = s.WriteStoredEvents(ctx, storage, events); err != nil {
			return out, err
		}
		if err = s.WritePinnedEntries(ctx, storage, pins); err != nil {
			return out, err
		}
		out.Migrated.Events, out.Migrated.Pinned = len(events), len(pins)
	}
	out.Manifest, err = Rebuild(ctx, s, storage)
	if err != nil {
		return out, err
	}
	_, err = s.ActivateStorage(ctx, storage)
	return out, err
}

func sortEvents(s *store.Store, events []store.Event) error {
	if len(events) < 2 {
		return nil
	}
	u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return err
	}
	defer u.Close()
	text := func(v any) string { return value.String(value.Or(v, "")) }
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if c := u.Compare(text(a["ts"]), text(b["ts"])); c != 0 {
			return c < 0
		}
		if d := value.Number(value.Or(a["seq"], 0)) - value.Number(value.Or(b["seq"], 0)); d != 0 {
			return d < 0
		}
		return u.Compare(text(a["eventId"]), text(b["eventId"])) < 0
	})
	return u.Err()
}

type session struct{ id, dir, space string }

// Windows can classify ReadDir on a regular file as not-exist. Only a truly
// absent optional directory is empty; retain the source ENOTDIR distinction.
func optionalDirectoryEntries(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	notDirectory := errors.Is(err, syscall.ENOTDIR)
	if os.IsNotExist(err) {
		info, statErr := os.Stat(dir)
		if statErr != nil && !os.IsNotExist(statErr) {
			return nil, statErr
		}
		notDirectory = statErr == nil && !info.IsDir()
		if !notDirectory {
			return nil, nil
		}
	}
	if notDirectory {
		return nil, &store.Error{Code: "ENOTDIR", Path: dir,
			Message: fmt.Sprintf("ENOTDIR: not a directory, scandir '%s'", dir)}
	}
	return entries, err
}

func legacy(ctx context.Context, s *store.Store, target string) ([]store.Event, []store.PinnedEntry, error) {
	sessions := []session{}
	for _, relative := range []string{".aios/context-db/sessions", "memory/context-db/sessions"} {
		dir := filepath.Join(s.WorkspaceRoot, relative)
		entries, err := optionalDirectoryEntries(dir)
		if err != nil {
			return nil, nil, err
		}
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "workspace-memory--") {
				space := strings.TrimPrefix(e.Name(), "workspace-memory--")
				if space == "" {
					space = "default"
				}
				sessions = append(sessions, session{e.Name(), filepath.Join(dir, e.Name()), space})
			}
		}
	}
	if len(sessions) > 1 {
		u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
		if err != nil {
			return nil, nil, err
		}
		defer u.Close()
		sort.SliceStable(sessions, func(i, j int) bool { return u.Compare(sessions[i].id, sessions[j].id) < 0 })
		if err = u.Err(); err != nil {
			return nil, nil, err
		}
	}
	events, pins := []store.Event{}, []store.PinnedEntry{}
	for _, session := range sessions {
		content, err := readText(filepath.Join(session.dir, "pinned.md"))
		if err != nil {
			return nil, nil, err
		}
		if content != "" {
			pins = append(pins, store.PinnedEntry{SafeSpace: store.SanitizeSpace(session.space), Content: content})
		}
		rows, err := store.ReadJSONL(ctx, filepath.Join(session.dir, "l2-events.jsonl"), false)
		if err != nil {
			return nil, nil, err
		}
		for _, raw := range rows.Rows {
			e, included, err := store.NewLegacyEvent(target, store.LegacyInput{Raw: raw, SessionID: session.id, Space: session.space, Index: len(events)})
			if err != nil {
				return nil, nil, err
			}
			if included {
				events = append(events, e)
			}
		}
	}
	return events, pins, nil
}
