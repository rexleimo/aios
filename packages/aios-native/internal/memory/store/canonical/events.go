package canonical

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/trust"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

var numericEventName = regexp.MustCompile(`^\d+\.json$`)
var timestampID = regexp.MustCompile(`[-:.TZ]`)

func projectFileError(err error) error {
	var parsed *files.ParseError
	if errors.As(err, &parsed) {
		return &Error{Code: parsed.Code, Path: parsed.Path, Line: parsed.Line, Message: parsed.Message, ParseMessage: parsed.ParseMessage}
	}
	return err
}

func (s *Store) nextSeq(ctx context.Context, storage, safeSpace string) (float64, error) {
	max := float64(0)
	if storage == "file" {
		view, err := files.DefaultReader.ReadJSONL(ctx, filepath.Join(s.MemoRoot, "file", "events.jsonl"), false)
		if err != nil {
			return 0, projectFileError(err)
		}
		for _, row := range view.Events {
			if n, ok := number(object(row)["seq"]); ok && n > max {
				max = n
			}
		}
	} else {
		// Allocation only needs a maximum, never traversal order. Keep ordinary
		// split writes independent of ICU initialization and availability.
		files, err := recursiveFiles(filepath.Join(s.MemoRoot, "split", "events", safeSpace), func(file string) bool { return numericEventName.MatchString(filepath.Base(file)) }, eventDirectoryEntries)
		if err != nil {
			return 0, err
		}
		for _, file := range files {
			n, _ := strconv.ParseFloat(strings.TrimSuffix(filepath.Base(file), ".json"), 64)
			if n > max {
				max = n
			}
		}
	}
	return max + 1, nil
}

// Append accepts the same authored fields as appendMemoEvent. Authority and
// sequence are derived here; caller role, claimStatus and provenance are ignored.
func (s *Store) Append(ctx context.Context, options map[string]any) (Event, error) {
	storage, err := s.storage(str(firstTruthy(options["storage"], "")))
	if err != nil {
		return nil, err
	}
	content := text(options["text"])
	if content == "" {
		return nil, fmt.Errorf("memo text is required")
	}
	sanitized, err := safety.SanitizeIngress(content, safety.Options{Target: "memo content"})
	if err != nil {
		return nil, err
	}
	content = sanitized.Text
	var result Event
	err = s.lockedWithOptions(ctx, options["lockOptions"], func() error {
		space := NormalizeSpace(str(firstTruthy(options["space"], "default")))
		safe := SanitizeSpace(space)
		scope, err := NormalizeScope(str(firstTruthy(options["scope"], "project_shared")))
		if err != nil {
			return err
		}
		_, agent, status, _ := authority(options["runtimeIdentity"], scope, str(firstTruthy(options["agent"], "")))
		requested := uniqueStrings(options["supersedes"], false)
		allowed := requested
		denied := []Event{}
		promotion := text(firstTruthy(options["promotionOf"], ""))
		patchTargets := uniqueStrings(options["patchOf"], false)
		if value := text(options["patchOf"]); value != "" && len(patchTargets) == 0 {
			patchTargets = []string{value}
		}
		evidenceRef := text(firstTruthy(options["evidenceRef"], ""))
		needsEvents := len(requested) > 0 || promotion != "" || len(patchTargets) > 0 || evidenceRef != ""
		events := []Event{}
		if needsEvents {
			events, err = s.Collect(ctx, storage, space)
			if err != nil {
				return err
			}
		}
		if len(requested) > 0 {
			allowed, denied = partitionSupersedes(Event{"space": space, "spaceKey": safe, "scope": scope, "agent": agent, "claimStatus": status, "promotionOf": promotion, "supersedes": requested}, events)
		}
		channel := text(firstTruthy(options["trustChannel"], options["channel"], ""))
		assigned := trust.Resolve(channel, text(options["trustClass"]))
		propagated := []trust.TrustClass{assigned}
		byID := map[string]Event{}
		for _, event := range events {
			byID[text(event["eventId"])] = event
		}
		inheritIDs := append([]string{}, allowed...)
		if promotion != "" {
			inheritIDs = append(inheritIDs, promotion)
		}
		inheritIDs = append(inheritIDs, patchTargets...)
		if evidenceRef != "" {
			if _, ok := byID[evidenceRef]; ok {
				inheritIDs = append(inheritIDs, evidenceRef)
			}
		}
		seenInherit := map[string]bool{}
		for _, id := range inheritIDs {
			if id == "" || seenInherit[id] {
				continue
			}
			seenInherit[id] = true
			if target, ok := byID[id]; ok {
				propagated = append(propagated, trust.Normalize(text(target["trustClass"])))
			}
		}
		seq, err := s.nextSeq(ctx, storage, safe)
		if err != nil {
			return err
		}
		fields := Event{}
		for k, v := range options {
			fields[k] = v
		}
		fields["text"] = content
		fields["trustClass"] = string(trust.LeastTrusted(propagated...))
		if len(sanitized.Redactions) > 0 {
			fields["redactions"] = sanitized.Redactions
		}
		fields["seq"], fields["supersedes"], fields["supersedeDenied"] = seq, allowed, denied
		if len(patchTargets) > 0 {
			fields["patchOf"] = patchTargets
		}
		e, err := constructEvent(storage, fields, authoredEvent)
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = s.writeEvent(storage, e, false); err != nil {
			return err
		}
		result = e
		return nil
	})
	return result, err
}

// Only the memo directory itself is optional. Missing dependencies used after a
// successful directory read must remain errors rather than empty collections.
func eventDirectoryEntries(dir string) ([]os.DirEntry, error) {
	return files.DirectoryEntries(dir)
}

// The JS owner sorts each directory before descending. Sorting the final file
// list changes stable ties across nested directories, so keep traversal local.
func (s *Store) eventEntries(dir string) ([]os.DirEntry, error) {
	entries, err := eventDirectoryEntries(dir)
	if err != nil || len(entries) < 2 {
		return entries, err
	}
	u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	sort.SliceStable(entries, func(i, j int) bool { return u.Compare(entries[i].Name(), entries[j].Name()) < 0 })
	return entries, u.Err()
}

func recursiveFiles(root string, predicate func(string) bool, readEntries func(string) ([]os.DirEntry, error)) ([]string, error) {
	files := []string{}
	var visit func(string) error
	visit = func(dir string) error {
		entries, err := readEntries(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			file := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if err := visit(file); err != nil {
					return err
				}
			} else if e.Type().IsRegular() && predicate(file) {
				files = append(files, file)
			}
		}
		return nil
	}
	err := visit(root)
	return files, err
}

func readJSONL(ctx context.Context, file string) ([]any, error) {
	view, err := ReadJSONL(ctx, file, false)
	return view.Rows, err
}

type ParseIssue struct {
	Path    string
	Line    int
	Message string
}
type JSONLView struct {
	Rows      []any
	Malformed []ParseIssue
}
type ReadOptions struct {
	Storage, Space    string
	TolerateMalformed bool
}
type EventView struct {
	Events    []Event
	Malformed []ParseIssue
	Exists    bool
	Path      string
}

func ReadJSONL(ctx context.Context, file string, tolerateMalformed bool) (JSONLView, error) {
	view := JSONLView{Rows: []any{}, Malformed: []ParseIssue{}}
	raw, err := files.DefaultReader.ReadJSONL(ctx, file, tolerateMalformed)
	if err != nil {
		return view, projectFileError(err)
	}
	view.Rows = append(view.Rows, raw.Events...)
	for _, issue := range raw.Malformed {
		view.Malformed = append(view.Malformed, ParseIssue{issue.Path, issue.Line, issue.Message})
	}
	return view, nil
}

func (s *Store) Collect(ctx context.Context, storage, space string) ([]Event, error) {
	return s.collect(ctx, storage, space, false)
}

func (s *Store) collect(ctx context.Context, storage, space string, tolerateMalformed bool) ([]Event, error) {
	view, err := s.ReadEvents(ctx, ReadOptions{storage, space, tolerateMalformed})
	return view.Events, err
}
func (s *Store) ReadEvents(ctx context.Context, options ReadOptions) (EventView, error) {
	return s.readEvents(ctx, options, false)
}

// ReadSourceEvents uses the same canonical read and normalization pipeline while
// retaining ordered nested values for the legacy protocol projection.
func (s *Store) ReadSourceEvents(ctx context.Context, options ReadOptions) (EventView, error) {
	return s.readEvents(ctx, options, true)
}

func (s *Store) readEvents(ctx context.Context, options ReadOptions, sourceValues bool) (EventView, error) {
	view := EventView{Events: []Event{}, Malformed: []ParseIssue{}}
	space, tolerateMalformed := options.Space, options.TolerateMalformed
	resolved, err := s.storage(options.Storage)
	if err != nil {
		return view, err
	}
	view.Path = filepath.Join(s.MemoRoot, resolved)
	probe := filepath.Join(view.Path, "events")
	if resolved == "file" {
		probe = filepath.Join(view.Path, "events.jsonl")
	}
	_, statErr := os.Stat(probe)
	view.Exists = statErr == nil
	if err = ctx.Err(); err != nil {
		return view, err
	}
	raw, err := s.ReadRaw(ctx, resolved, space, tolerateMalformed)
	if err != nil {
		return view, err
	}
	for _, issue := range raw.Malformed {
		view.Malformed = append(view.Malformed, ParseIssue{issue.Path, issue.Line, issue.Message})
	}
	for _, row := range raw.Events {
		event, err := normalizeRow(row, resolved)
		if err != nil {
			return view, err
		}
		if event == nil {
			continue
		}
		if resolved == "file" && space != "" && event["spaceKey"] != SanitizeSpace(space) {
			continue
		}
		view.Events = append(view.Events, event)
	}
	return view, nil
}

// WriteStoredEvents reconstructs ordered, already-governed rows without authored
// authority, a migration-wide lock, target deletion, or config activation.
func (s *Store) WriteStoredEvents(ctx context.Context, storage string, events []Event) error {
	resolved, err := NormalizeStorage(storage)
	if err != nil {
		return err
	}
	events, err = SortEventsAscending(events, s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return err
	}
	next := map[string]float64{}
	for i, row := range events {
		if err = ctx.Err(); err != nil {
			return err
		}
		fields := Event{}
		for k, v := range row {
			fields[k] = v
		}
		seq := float64(i + 1)
		if resolved == "split" {
			safe := str(firstTruthy(row["spaceKey"], SanitizeSpace(str(row["space"]))))
			var ok bool
			seq, ok = next[safe]
			if !ok {
				seq, err = s.nextSeq(ctx, resolved, safe)
				if err != nil {
					return err
				}
			}
			next[safe] = seq + 1
		}
		fields["seq"] = seq
		fields["trustedProvenance"] = fields["provenance"]
		e, err := CreateEvent(resolved, fields)
		if err != nil {
			return err
		}
		if err = s.writeEvent(resolved, e, true); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) writeEvent(storage string, e Event, _ bool) error {
	wire := storedDocument(e)
	if storage == "split" {
		data, err := json.MarshalIndent(wire, "", "  ")
		if err != nil {
			return err
		}
		return atomicText(filepath.Join(s.MemoRoot, "split/events", str(e["spaceKey"]), fmt.Sprintf("%012s.json", formatNumber(e["seq"].(float64)))), string(data)+"\n")
	}
	data, err := json.Marshal(wire)
	if err != nil {
		return err
	}
	file := filepath.Join(s.MemoRoot, "file/events.jsonl")
	if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	closed := f.Close()
	if err == nil {
		err = closed
	}
	return err
}
