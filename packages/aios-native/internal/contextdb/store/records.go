package store

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet/schema"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/trust"
)

func (s *Store) GetSessionMeta(ctx context.Context, id string) (contextdb.Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ReadJSON(s.SessionPaths(id).Meta)
}
func (s *Store) ListSessions(ctx context.Context) ([]contextdb.Record, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, "sessions"))
	if err != nil {
		return []contextdb.Record{}, nil
	}
	rows := []contextdb.Record{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() {
			continue
		}
		meta, err := ReadJSON(s.SessionPaths(entry.Name()).Meta)
		if err == nil && meta != nil {
			rows = append(rows, meta)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return property(rows[i], "updatedAt") > property(rows[j], "updatedAt") })
	return rows, nil
}
func (s *Store) FindLatestSession(ctx context.Context, agent, project string) (contextdb.Record, error) {
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	var row contextdb.Record
	err := s.WithSidecarRead(ctx, func(index contextdb.Index) error {
		var err error
		row, err = index.LatestSession(ctx, agent, project)
		return err
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil && row != nil {
		path := s.SessionPaths(stringValue(row["sessionId"])).Meta
		if exists(path) {
			if meta, err := ReadJSON(path); err == nil {
				return meta, nil
			}
		}
	}
	rows, err := s.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	for _, meta := range rows {
		if meta["agent"] == agent && (project == "" || meta["project"] == project) {
			return meta, nil
		}
	}
	return nil, nil
}

var slugParts = regexp.MustCompile(`[^a-z0-9]+`)

func (s *Store) CreateSession(ctx context.Context, input contextdb.Record) (contextdb.Record, error) {
	if !truthy(input["agent"]) || !truthy(input["project"]) || !truthy(input["goal"]) {
		return nil, fmt.Errorf("createSession requires agent, project, and goal")
	}
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	id := ""
	if truthy(input["sessionId"]) {
		id = stringValue(input["sessionId"])
	} else {
		slug := strings.Trim(slugParts.ReplaceAllString(lower(stringValue(input["agent"])), "-"), "-")
		if slug == "" {
			slug = "session"
		}
		suffix, err := randomSuffix()
		if err != nil {
			return nil, err
		}
		stamp := strings.NewReplacer("-", "", ":", "", ".", "").Replace(s.iso())
		id = slug + "-" + stamp[:15] + "-" + suffix
	}
	paths := s.SessionPaths(id)
	if err := os.Mkdir(paths.Dir, 0755); err != nil {
		return nil, err
	}
	ts := s.iso()
	tags := fallback(input["tags"], []string{})
	meta := contextdb.Record{"schemaVersion": 1, "sessionId": id, "agent": input["agent"], "project": input["project"], "goal": input["goal"], "tags": tags, "status": "running", "createdAt": ts, "updatedAt": ts}
	if err := writeJSON(paths.Meta, meta); err != nil {
		return nil, err
	}
	if err := writeAtomic(paths.Summary, "# Session "+id+"\n\nPending first checkpoint.\n"); err != nil {
		return nil, err
	}
	for _, path := range []string{paths.Checkpoints, paths.Events} {
		if err := ensureFile(path, ""); err != nil {
			return nil, err
		}
	}
	if err := writeJSON(paths.State, contextdb.Record{"sessionId": id, "lastEventAt": nil, "lastEventSeq": 0, "lastCheckpointAt": nil, "lastCheckpointSeq": 0, "status": "running", "nextActions": []string{}}); err != nil {
		return nil, err
	}
	if err := appendJSON(s.indexPath("sessions"), contextdb.Record{"sessionId": id, "agent": input["agent"], "project": input["project"], "goal": input["goal"], "tags": tags, "createdAt": ts}); err != nil {
		return nil, err
	}
	_ = s.Index.UpsertSession(ctx, sessionRow(meta))
	return meta, nil
}

func (s *Store) touchMeta(id string, status any, changeStatus bool) (contextdb.Record, error) {
	meta, err := ReadJSON(s.SessionPaths(id).Meta)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		return nil, fmt.Errorf("session metadata is null")
	}
	if changeStatus {
		meta["status"] = status
	}
	meta["updatedAt"] = s.iso()
	if err = writeJSON(s.SessionPaths(id).Meta, meta); err != nil {
		return nil, err
	}
	return meta, nil
}

func (s *Store) AppendEvent(ctx context.Context, input contextdb.Record) (contextdb.Record, error) {
	if !truthy(input["sessionId"]) || !truthy(input["role"]) || !truthy(input["text"]) {
		return nil, fmt.Errorf("appendEvent requires sessionId, role, and text")
	}
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	id := stringValue(input["sessionId"])
	paths := s.SessionPaths(id)
	var result contextdb.Record
	err := s.withSessionLock(ctx, id, func() error {
		state, err := ReadJSON(paths.State)
		if err != nil {
			return err
		}
		if state == nil {
			return fmt.Errorf("session state is null")
		}
		seq := sequenceNumber(state["lastEventSeq"]) + 1
		kind := input["kind"]
		if !truthy(kind) {
			kind = "message"
		}
		rawText := stringValue(input["text"])
		sanitized, sanitizeErr := safety.SanitizeIngress(rawText, safety.Options{Target: "contextdb event"})
		if sanitizeErr != nil {
			return sanitizeErr
		}
		channel := optionalString(input["trustChannel"])
		if channel == "" {
			channel = optionalString(input["channel"])
		}
		if channel == "" && optionalString(input["role"]) == "tool" {
			channel = "tool"
		}
		trustClass := trust.Resolve(channel, optionalString(input["trustClass"]))
		event := contextdb.Record{"seq": seq, "ts": s.iso(), "role": input["role"], "kind": kind, "text": sanitized.Text, "refs": stringsList(input["refs"], true, true)}
		if trustClass != trust.ModelGenerated {
			event["trustClass"] = string(trustClass)
		}
		if len(sanitized.Redactions) > 0 {
			event["redactions"] = sanitized.Redactions
		}
		if turn := normalizeTurn(input["turn"]); turn != nil {
			event["turn"] = turn
		}
		last, err := readLastJSONL(paths.Events)
		if err != nil {
			return err
		}
		if last != nil && eventSignature(last) == eventSignature(event) && math.Abs(float64(epoch(event["ts"])-epoch(last["ts"]))) <= 30000 {
			result = last
			return nil
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = appendJSON(paths.Events, event); err != nil {
			return err
		}
		meta, err := s.touchMeta(id, nil, false)
		if err != nil {
			return err
		}
		state["lastEventAt"] = event["ts"]
		state["lastEventSeq"] = seq
		if err = writeJSON(paths.State, state); err != nil {
			return err
		}
		indexed := s.indexedEvent(meta, event, seq)
		if err = appendJSON(s.indexPath("events"), indexed); err != nil {
			return err
		}
		if err = s.Index.UpsertSession(ctx, sessionRow(meta)); err == nil {
			_ = s.Index.UpsertEvent(ctx, indexed)
		}
		result = event
		return nil
	})
	return result, err
}

func (s *Store) WriteCheckpoint(ctx context.Context, input contextdb.Record) (contextdb.Record, error) {
	if !truthy(input["sessionId"]) || !truthy(input["summary"]) {
		return nil, fmt.Errorf("writeCheckpoint requires sessionId and summary")
	}
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	id := stringValue(input["sessionId"])
	paths := s.SessionPaths(id)
	status := fallback(input["status"], "running")
	var result contextdb.Record
	err := s.withSessionLock(ctx, id, func() error {
		state, err := ReadJSON(paths.State)
		if err != nil {
			return err
		}
		if state == nil {
			return fmt.Errorf("session state is null")
		}
		seq := sequenceNumber(state["lastCheckpointSeq"]) + 1
		checkpoint := contextdb.Record{"seq": seq, "ts": s.iso(), "status": status, "summary": input["summary"], "nextActions": fallback(input["nextActions"], []string{}), "artifacts": fallback(input["artifacts"], []string{})}
		if telemetry := normalizeTelemetry(input["telemetry"]); telemetry != nil {
			checkpoint["telemetry"] = telemetry
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = appendJSON(paths.Checkpoints, checkpoint); err != nil {
			return err
		}
		meta, err := s.touchMeta(id, status, true)
		if err != nil {
			return err
		}
		cont := continuity(meta, checkpoint)
		if err = writeAtomic(paths.Summary, summaryMarkdown(meta, checkpoint)); err != nil {
			return err
		}
		if err = writeAtomic(paths.ContinuitySummary, continuityMarkdown(cont)); err != nil {
			return err
		}
		if err = writeJSON(paths.ContinuityJSON, cont); err != nil {
			return err
		}
		state["lastCheckpointAt"] = checkpoint["ts"]
		state["lastCheckpointSeq"] = seq
		state["status"] = status
		state["nextActions"] = checkpoint["nextActions"]
		if err = writeJSON(paths.State, state); err != nil {
			return err
		}
		indexed := s.indexedCheckpoint(meta, checkpoint, seq)
		if err = appendJSON(s.indexPath("checkpoints"), indexed); err != nil {
			return err
		}
		if err = s.Index.UpsertSession(ctx, sessionRow(meta)); err == nil {
			_ = s.Index.UpsertCheckpoint(ctx, indexed)
		}
		result = checkpoint
		return nil
	})
	return result, err
}

func (s *Store) WriteContinuity(ctx context.Context, session string, input contextdb.Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	row, err := schema.Continuity(input, session, s.iso())
	if err != nil {
		return err
	}
	fields := schema.Fields(row)
	paths := s.SessionPaths(fields["sessionId"].(string))
	if err = os.MkdirAll(paths.Dir, 0755); err != nil {
		return err
	}
	// Source starts both atomic writes. Join both operations before returning,
	// retaining an actual partial result if one destination fails.
	finished := make(chan error, 2)
	go func() { finished <- writeAtomic(paths.ContinuitySummary, continuityMarkdown(fields)) }()
	go func() { finished <- writeJSON(paths.ContinuityJSON, row) }()
	first, second := <-finished, <-finished
	if first != nil {
		return first
	}
	return second
}

func (s *Store) WriteHandoff(ctx context.Context, session string, input contextdb.Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	row, err := schema.Handoff(input, session, s.iso())
	if err != nil {
		return err
	}
	file := filepath.Join(s.SessionPaths(trim(session)).Dir, "handoff.json")
	if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	return writeJSON(file, row)
}

func TouchedFiles(workspace, callerCWD string, values ...string) []string {
	return schema.TouchedFiles(workspace, callerCWD, values...)
}

func bullets(v any, empty string) string {
	items := array(v)
	if len(items) == 0 {
		return empty
	}
	lines := []string{}
	for _, item := range items {
		lines = append(lines, "- "+stringValue(item))
	}
	return strings.Join(lines, "\n")
}
func summaryMarkdown(meta, checkpoint contextdb.Record) string {
	return strings.Join([]string{"# Session " + property(meta, "sessionId"), "", "- Agent: " + property(meta, "agent"), "- Project: " + property(meta, "project"), "- Goal: " + property(meta, "goal"), "- Status: " + property(checkpoint, "status"), "- Updated: " + property(checkpoint, "ts"), "", "## Summary", property(checkpoint, "summary"), "", "## Next Actions", bullets(checkpoint["nextActions"], "- (none)"), "", "## Telemetry", strings.Join(telemetryLines(checkpoint["telemetry"]), "\n"), "", "## Artifacts", bullets(checkpoint["artifacts"], "- (none)"), ""}, "\n")
}
func continuity(meta, checkpoint contextdb.Record) contextdb.Record {
	intent := meta["goal"]
	if !truthy(intent) {
		intent = "continue current session"
	}
	summary := checkpoint["summary"]
	if !truthy(summary) {
		summary = "No checkpoint summary recorded yet."
	}
	return contextdb.Record{"schemaVersion": 1, "sessionId": meta["sessionId"], "intent": intent, "summary": summary, "touchedFiles": stringsList(checkpoint["artifacts"], false, false), "nextActions": stringsList(checkpoint["nextActions"], false, false), "updatedAt": checkpoint["ts"]}
}
func continuityMarkdown(row contextdb.Record) string {
	return strings.Join([]string{"# Continuity Summary", "", "- Session: " + property(row, "sessionId"), "- Intent: " + property(row, "intent"), "- Updated: " + property(row, "updatedAt"), "", "## Current State", property(row, "summary"), "", "## Touched Files", bullets(row["touchedFiles"], "- (none recorded)"), "", "## Next Actions", bullets(row["nextActions"], "- (none recorded)"), ""}, "\n")
}
func optionalString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return stringValue(v)
}
