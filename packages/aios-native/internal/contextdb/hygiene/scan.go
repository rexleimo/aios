package hygiene

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	memstore "github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type summary struct {
	sessions, events, checkpoints, exports, staleExports, noise int
	reasons                                                     map[string]int
}

// Hygiene counts every nonempty physical row, including malformed JSON as an
// empty-text candidate. Canonical-store readers intentionally have other rules.
func rows(file string) ([]contextdb.Record, error) {
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return []contextdb.Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := []contextdb.Record{}
	for _, line := range strings.Split(text16.DecodeUTF8(raw), "\n") {
		if trim(line) == "" {
			continue
		}
		var value any
		_ = text16.Unmarshal([]byte(line), &value)
		row, ok := value.(map[string]any)
		if !ok {
			row = contextdb.Record{}
		}
		result = append(result, row)
	}
	return result, nil
}

func entries(directory string) ([]os.DirEntry, error) {
	result, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return []os.DirEntry{}, nil
	}
	return result, err
}

func trim(text string) string { return text16.TrimSpace(text) }

func noiseReason(row contextdb.Record, lower func(string) (string, error)) (string, error) {
	text, _ := row["text"].(string)
	text = trim(text)
	length := memstore.LengthUTF16(text)
	if length == 0 {
		return "empty_text", nil
	}
	if length <= 3 {
		return "tiny_text", nil
	}
	normalized, err := lower(text)
	if err != nil {
		return "", err
	}
	tokens := strings.FieldsFunc(normalized, func(r rune) bool { return !text16.IsLetter(r) && !text16.IsNumber(r) })
	unique := map[string]bool{}
	for _, token := range tokens {
		unique[token] = true
	}
	if len(tokens) >= 3 && len(unique) == 1 {
		return "low_signal_repetition", nil
	}
	if length < 40 {
		for _, prefix := range []string{"debug", "trace", "log", "todo"} {
			if strings.HasPrefix(normalized, prefix) {
				rest := []rune(normalized[len(prefix):])
				if len(rest) > 0 && (rest[0] == ':' || rest[0] == '-' || trim(string(rest[0])) == "") {
					return "internal_scaffold", nil
				}
			}
		}
	}
	return "", nil
}

func scan(ctx context.Context, data *store.Store) (summary, error) {
	result := summary{reasons: map[string]int{}}
	sessionIDs := map[string]bool{}
	sessions, err := entries(filepath.Join(data.Root, "sessions"))
	if err != nil {
		return result, err
	}
	var engine *icu.Engine
	defer func() {
		if engine != nil {
			engine.Close()
		}
	}()
	lower := func(text string) (string, error) {
		if engine == nil {
			var loadErr error
			engine, loadErr = icu.NewWithDirectory(data.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
			if loadErr != nil {
				return "", loadErr
			}
		}
		value := engine.Lower(text)
		return value, engine.Err()
	}
	for _, entry := range sessions {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if !entry.IsDir() {
			continue
		}
		sessionIDs[entry.Name()] = true
		root := filepath.Join(data.Root, "sessions", entry.Name())
		events, err := rows(filepath.Join(root, "l2-events.jsonl"))
		if err != nil {
			return result, err
		}
		checkpoints, err := rows(filepath.Join(root, "l1-checkpoints.jsonl"))
		if err != nil {
			return result, err
		}
		result.events += len(events)
		result.checkpoints += len(checkpoints)
		for _, row := range events {
			reason, err := noiseReason(row, lower)
			if err != nil {
				return result, err
			}
			if reason != "" {
				result.noise++
				result.reasons[reason]++
			}
		}
	}
	result.sessions = len(sessionIDs)
	exports, err := entries(filepath.Join(data.Root, "exports"))
	if err != nil {
		return result, err
	}
	for _, entry := range exports {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		result.exports++
		belongs := false
		for id := range sessionIDs {
			if entry.Name() == id+".md" || strings.HasPrefix(entry.Name(), id+"-") {
				belongs = true
				break
			}
		}
		if !belongs {
			result.staleExports++
		}
	}
	return result, nil
}
