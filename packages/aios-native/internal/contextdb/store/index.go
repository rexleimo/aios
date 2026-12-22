package store

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/trust"
)

var syncTimes = struct {
	sync.Mutex
	last map[string]int64
}{last: map[string]int64{}}

func (s *Store) SyncIndex(ctx context.Context, force bool) (contextdb.Record, error) {
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	return s.syncIncremental(ctx, force)
}
func (s *Store) syncIncremental(ctx context.Context, force bool) (contextdb.Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.requireIndex(); err != nil {
		return nil, err
	}
	started := s.Now().UnixMilli()
	result := contextdb.Record{"ok": true, "mode": "incremental", "workspaceRoot": s.WorkspaceRoot, "dbPath": s.DBPath, "forced": force, "skippedByThrottle": false, "scannedSessions": 0, "upsertedSessions": 0, "scannedEvents": 0, "upsertedEvents": 0, "scannedCheckpoints": 0, "upsertedCheckpoints": 0}
	syncTimes.Lock()
	last := syncTimes.last[s.WorkspaceRoot]
	syncTimes.Unlock()
	if !force && started-last < 1500 {
		result["skippedByThrottle"] = true
		result["tookMs"] = s.Now().UnixMilli() - started
		result["syncedAt"] = s.iso()
		return result, nil
	}
	if err := s.ensureLayout(ctx); err != nil {
		return nil, err
	}
	if err := s.Index.Ensure(ctx); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, "sessions"))
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() {
			continue
		}
		result["scannedSessions"] = result["scannedSessions"].(int) + 1
		paths := s.SessionPaths(entry.Name())
		meta, readErr := ReadJSON(paths.Meta)
		if readErr != nil {
			continue
		}
		if meta == nil {
			return nil, fmt.Errorf("cannot index null session metadata")
		}
		if err = s.Index.UpsertSession(ctx, sessionRow(meta)); err != nil {
			return nil, err
		}
		result["upsertedSessions"] = result["upsertedSessions"].(int) + 1
		seqs, err := s.Index.IndexedSeqs(ctx, stringValue(meta["sessionId"]))
		if err != nil {
			return nil, err
		}
		lastEvent, lastCheckpoint := seqs.EventSeq, seqs.CheckpointSeq
		hasState := false
		if state, err := ReadJSON(paths.State); err == nil && state != nil {
			hasState = true
			lastEvent = math.Max(lastEvent, stateSequence(state["lastEventSeq"]))
			lastCheckpoint = math.Max(lastCheckpoint, stateSequence(state["lastCheckpointSeq"]))
		}
		if !hasState || lastEvent > seqs.EventSeq {
			rows, err := ReadJSONL(paths.Events)
			if err != nil {
				return nil, err
			}
			result["scannedEvents"] = result["scannedEvents"].(int) + len(rows)
			for i, row := range rows {
				if row == nil {
					return nil, fmt.Errorf("cannot index null event")
				}
				seq := rowSequence(row, i)
				if seq <= seqs.EventSeq {
					continue
				}
				if err = s.Index.UpsertEvent(ctx, s.indexedEvent(meta, row, seq)); err != nil {
					return nil, err
				}
				result["upsertedEvents"] = result["upsertedEvents"].(int) + 1
			}
		}
		if !hasState || lastCheckpoint > seqs.CheckpointSeq {
			rows, err := ReadJSONL(paths.Checkpoints)
			if err != nil {
				return nil, err
			}
			result["scannedCheckpoints"] = result["scannedCheckpoints"].(int) + len(rows)
			for i, row := range rows {
				if row == nil {
					return nil, fmt.Errorf("cannot index null checkpoint")
				}
				seq := rowSequence(row, i)
				if seq <= seqs.CheckpointSeq {
					continue
				}
				if err = s.Index.UpsertCheckpoint(ctx, s.indexedCheckpoint(meta, row, seq)); err != nil {
					return nil, err
				}
				result["upsertedCheckpoints"] = result["upsertedCheckpoints"].(int) + 1
			}
		}
	}
	finished := s.Now().UnixMilli()
	syncTimes.Lock()
	syncTimes.last[s.WorkspaceRoot] = finished
	syncTimes.Unlock()
	result["tookMs"] = finished - started
	result["syncedAt"] = s.iso()
	return result, nil
}

func (s *Store) RebuildIndex(ctx context.Context) (contextdb.Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.requireIndex(); err != nil {
		return nil, err
	}
	started := s.Now().UnixMilli()
	if err := s.ensureLayout(ctx); err != nil {
		return nil, err
	}
	if err := s.Index.Recreate(ctx); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, "sessions"))
	if err != nil {
		return nil, err
	}
	sessions, events, checkpoints := 0, 0, 0
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() {
			continue
		}
		paths := s.SessionPaths(entry.Name())
		meta, readErr := ReadJSON(paths.Meta)
		if readErr != nil {
			continue
		}
		if meta == nil {
			return nil, fmt.Errorf("cannot index null session metadata")
		}
		if err = s.Index.UpsertSession(ctx, sessionRow(meta)); err != nil {
			return nil, err
		}
		sessions++
		rows, err := ReadJSONL(paths.Events)
		if err != nil {
			return nil, err
		}
		for i, row := range rows {
			if err = ctx.Err(); err != nil {
				return nil, err
			}
			if row == nil {
				return nil, fmt.Errorf("cannot index null event")
			}
			if err = s.Index.UpsertEvent(ctx, s.indexedEvent(meta, row, rowSequence(row, i))); err != nil {
				return nil, err
			}
			events++
		}
		rows, err = ReadJSONL(paths.Checkpoints)
		if err != nil {
			return nil, err
		}
		for i, row := range rows {
			if err = ctx.Err(); err != nil {
				return nil, err
			}
			if row == nil {
				return nil, fmt.Errorf("cannot index null checkpoint")
			}
			if err = s.Index.UpsertCheckpoint(ctx, s.indexedCheckpoint(meta, row, rowSequence(row, i))); err != nil {
				return nil, err
			}
			checkpoints++
		}
	}
	finished := s.Now().UnixMilli()
	syncTimes.Lock()
	syncTimes.last[s.WorkspaceRoot] = finished
	syncTimes.Unlock()
	return contextdb.Record{"ok": true, "workspaceRoot": s.WorkspaceRoot, "dbPath": s.DBPath, "sessions": sessions, "events": events, "checkpoints": checkpoints, "tookMs": finished - started}, nil
}

var recoverableSidecar = regexp.MustCompile(`(?i)sqlite|database|no such table|cannot open`)

func (s *Store) WithSidecarRead(ctx context.Context, reader func(contextdb.Index) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.requireIndex(); err != nil {
		return err
	}
	if reader == nil {
		return fmt.Errorf("sidecar reader is required")
	}
	if !exists(s.DBPath) {
		if _, err := s.RebuildIndex(ctx); err != nil {
			return err
		}
	}
	_, _ = s.syncIncremental(ctx, false)
	if err := ctx.Err(); err != nil {
		return err
	}
	err := reader(s.Index)
	if err == nil {
		return nil
	}
	if !recoverableSidecar.MatchString(err.Error()) {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, syncErr := s.syncIncremental(ctx, true); syncErr == nil {
		if readErr := reader(s.Index); readErr == nil {
			return nil
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.RebuildIndex(ctx); err != nil {
		return err
	}
	return reader(s.Index)
}

func sessionRow(meta contextdb.Record) contextdb.Record {
	out := contextdb.Record{}
	for _, key := range []string{"sessionId", "agent", "project", "goal", "tags", "createdAt", "updatedAt"} {
		if value, ok := meta[key]; ok {
			out[key] = value
		}
	}
	return out
}
func (s *Store) indexedEvent(meta, event contextdb.Record, seq float64) contextdb.Record {
	ts, ok := event["ts"].(string)
	if !ok || ts == "" {
		ts = s.iso()
	}
	id := stringValue(meta["sessionId"])
	out := contextdb.Record{"eventId": id + "#" + idNumber(seq), "sessionId": meta["sessionId"], "seq": seq, "ts": ts, "tsEpoch": epoch(ts), "refs": stringsList(event["refs"], true, true), "textHash": hashText(inline(event["text"])), "signatureHash": eventSignature(event), "trustClass": string(trust.Normalize(stringValue(event["trustClass"])))}
	for _, key := range []string{"project", "agent"} {
		if value, ok := meta[key]; ok {
			out[key] = value
		}
	}
	for _, key := range []string{"role", "kind", "text"} {
		if value, ok := event[key]; ok {
			out[key] = value
		}
	}
	if turn := normalizeTurn(event["turn"]); turn != nil {
		out["turn"] = turn
	}
	if redactions, ok := event["redactions"]; ok {
		out["redactions"] = redactions
	}
	return out
}
func (s *Store) indexedCheckpoint(meta, checkpoint contextdb.Record, seq float64) contextdb.Record {
	ts, ok := checkpoint["ts"].(string)
	if !ok || ts == "" {
		ts = s.iso()
	}
	id := stringValue(meta["sessionId"])
	out := contextdb.Record{"checkpointId": id + "#C" + idNumber(seq), "sessionId": meta["sessionId"], "seq": seq, "ts": ts, "tsEpoch": epoch(ts), "nextActions": fallback(checkpoint["nextActions"], []string{}), "artifacts": fallback(checkpoint["artifacts"], []string{})}
	for _, key := range []string{"project", "agent"} {
		if value, ok := meta[key]; ok {
			out[key] = value
		}
	}
	for _, key := range []string{"status", "summary"} {
		if value, ok := checkpoint[key]; ok {
			out[key] = value
		}
	}
	if telemetry := normalizeTelemetry(checkpoint["telemetry"]); telemetry != nil {
		out["telemetry"] = telemetry
	}
	return out
}
