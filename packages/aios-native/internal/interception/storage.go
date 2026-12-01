package interception

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type rawRef struct {
	id, hash string
	bytes    int
}

func (r *rawRef) pointer() j.Value {
	return j.Obj(j.Field("ref_id", j.Str(r.id)), j.Field("kind", j.Str("raw")), j.Field("sha256", j.Str(r.hash)), j.Field("bytes", j.Num(float64(r.bytes))))
}
func sanitize(s string) string {
	if s == "" {
		s = "default"
	}
	units := text16.Units(s)
	if len(units) > 128 {
		units = units[:128]
	}
	for i, c := range units {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			units[i] = '_'
		}
	}
	return text16.FromUnits(units)
}

// StateRoot mirrors the canonical environment state-root resolver. Relative
// overrides resolve against workspace; only '~' and '~/' expand home.
func StateRoot(workspace string) (string, error) {
	if workspace == "" {
		var err error
		workspace, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	raw := j.Trim(os.Getenv("AIOS_PROJECT_STATE_DIR"))
	if raw == "" {
		return filepath.Join(root, ".aios"), nil
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if raw == "~" {
			raw = home
		} else {
			raw = filepath.Join(home, raw[2:])
		}
	}
	if !filepath.IsAbs(raw) {
		if runtime.GOOS == "windows" && (strings.HasPrefix(raw, `\`) || strings.HasPrefix(raw, "/")) {
			return filepath.Abs(raw)
		}
		volume := filepath.VolumeName(raw)
		if runtime.GOOS == "windows" && volume != "" {
			if !strings.EqualFold(volume, filepath.VolumeName(root)) {
				return filepath.Abs(raw)
			}
			raw = strings.TrimPrefix(raw, volume)
		}
		raw = filepath.Join(root, raw)
	}
	return filepath.Abs(raw)
}
func iso(now func() time.Time) string { return now().UTC().Format("2006-01-02T15:04:05.000Z") }
func writeRef(workspace, session string, host j.Value, kind, source, raw, command, tool string, cwd j.Value, strategy string, now func() time.Time) (*rawRef, error) {
	root, err := StateRoot(workspace)
	if err != nil {
		return nil, err
	}
	root = filepath.Join(root, "interception", "refs", sanitize(session))
	if err = os.MkdirAll(root, 0777); err != nil {
		return nil, err
	}
	body := []byte(text16.UTF8(raw))
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	stamp := iso(now)
	digits := ""
	for _, c := range stamp {
		if c >= '0' && c <= '9' {
			digits += string(c)
		}
	}
	if len(digits) > 14 {
		digits = digits[:14]
	}
	prefix := kind
	if prefix == "" {
		prefix = "raw"
	}
	id := strings.ReplaceAll(sanitize(prefix), ".", "-") + "-" + digits + "-" + hash[:12]
	meta := j.Obj(j.Field("ref_id", j.Str(id)), j.Field("session_id", j.Str(sanitize(session))), j.Field("host", host),
		j.Field("kind", j.Str(kind)), j.Field("source", j.Str(source)), j.Field("command", j.Str(command)), j.Field("tool", j.Str(tool)),
		j.Field("cwd", cwd), j.Field("created_at", j.Str(iso(now))), j.Field("ttl_days", j.Num(30)), j.Field("raw_bytes", j.Num(float64(len(body)))),
		j.Field("sha256", j.Str(hash)), j.Field("redaction_status", j.Str("not_scanned")), j.Field("contains_secret_signal", j.Bool(false)),
		j.Field("privacy_level", j.Str("unknown")), j.Field("strategy", j.Str(strategy)))
	encoded, err := j.Stringify(meta, 2)
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(root, id+".raw"), body, 0666); err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(root, id+".meta.json"), encoded, 0666); err != nil {
		return nil, err
	}
	return &rawRef{id: id, hash: hash, bytes: len(body)}, nil
}
func writeMetrics(workspace, session string, p j.Value, kind string, m j.Value, ref *rawRef, now func() time.Time) error {
	root, err := StateRoot(workspace)
	if err != nil {
		return err
	}
	file := filepath.Join(root, "interception", "metrics", sanitize(session)+".jsonl")
	if err = os.MkdirAll(filepath.Dir(file), 0777); err != nil {
		return err
	}
	refs := p.Get("refs")
	first := j.Value{}
	if len(refs.Items) > 0 {
		first = refs.Items[0].Get("ref_id")
	}
	refID := j.Str("")
	if ref != nil {
		refID = j.Str(ref.id)
	}
	metric := p.Get("metrics")
	record := j.Obj(j.Field("ts", j.Str(iso(now))), j.Field("session_id", j.Str(session)), j.Field("host", p.Get("host")), j.Field("source", p.Get("source")), j.Field("kind", j.Str(kind)),
		j.Field("event_kind", j.First(m.Get("eventKind"), p.Get("event_kind"), j.Str(event(kind)))),
		j.Field("client_id", j.First(m.Get("clientId"), p.Get("client_id"), p.Get("host"))), j.Field("agent_id", j.First(m.Get("agentId"), p.Get("agent_id"), j.Str(""))),
		j.Field("host_level", j.First(m.Get("hostLevel"), p.Get("host_level"), j.Str(""))), j.Field("layer", j.First(m.Get("layer"), p.Get("layer"), j.Str("refs"))),
		j.Field("mode", j.First(m.Get("mode"), p.Get("mode"), j.Str(""))), j.Field("fallback_reason", j.First(m.Get("fallbackReason"), p.Get("fallback_reason"), j.Str(""))),
		j.Field("uncontrolled", j.Bool(isTrue(m.Get("uncontrolled")) || isTrue(p.Get("uncontrolled")))),
		j.Field("policy_violation", j.Bool(isTrue(m.Get("policyViolation")) || isTrue(p.Get("policy_violation")))),
		j.Field("compliance_status", j.First(m.Get("complianceStatus"), p.Get("compliance_status"), j.Str(""))), j.Field("ref_id", j.First(first, refID, j.Str(""))))
	for _, k := range []string{"raw_bytes", "compact_bytes", "saved_bytes", "saving_ratio", "strategy", "raw_tokens_estimate", "compact_tokens_estimate"} {
		record.Set(k, metric.Get(k))
	}
	record.Set("refs_count", j.Num(float64(len(refs.Items))))
	record.Set("safety_requires_human", j.Bool(isTrue(p.Get("safety").Get("requires_human"))))
	record.Set("raw_contains_sentinel", j.Bool(false))
	b, err := j.Stringify(record, 0)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0666)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(b, '\n'))
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

var errUncontrolledClientRequired = errors.New("turn compression clientId is required")

// TurnAuditMetadata contains already resolved caller facts. Mode is the original
// compression preset's metrics label; AgentID is its agent namespace. Empty
// fields stay empty. The producer does not resolve configuration or environment.
type TurnAuditMetadata struct {
	HostLevel string
	AgentID   string
	Mode      string
}

// UncontrolledTurnRequest describes one failed managed boundary. ClientID is the
// host/client identity, distinct from Metadata.AgentID. Text is counted as UTF-8
// bytes but is never stored in the audit record or a raw reference.
type UncontrolledTurnRequest struct {
	Workspace, Session, ClientID, Event, Text, Cause string
	Metadata                                         TurnAuditMetadata
}

// RecordUncontrolledTurn retains the accepted positional default L2/tight ABI.
func RecordUncontrolledTurn(ctx context.Context, workspace, session, agent, event, text, cause string) error {
	return RecordUncontrolledTurnWithMetadata(ctx, UncontrolledTurnRequest{
		Workspace: workspace, Session: session, ClientID: agent,
		Event: event, Text: text, Cause: cause,
		Metadata: TurnAuditMetadata{HostLevel: "L2", Mode: "tight"},
	})
}

// RecordUncontrolledTurnWithMetadata writes the canonical failure audit while
// preserving the caller's actual host level, namespace and preset. It never
// stores output, creates a raw ref, claims savings or suppresses sink failures.
func RecordUncontrolledTurnWithMetadata(ctx context.Context, in UncontrolledTurnRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	client := text16.TrimSpace(in.ClientID)
	if client == "" {
		return errUncontrolledClientRequired
	}
	session := in.Session
	if session == "" {
		session = "default"
	}
	raw := len(text16.UTF8(in.Text))
	tokens := math.Ceil(float64(raw) / 4)
	metadata := j.Obj(j.Field("eventKind", j.Str("uncontrolled_host_output")), j.Field("clientId", j.Str(client)), j.Field("agentId", j.Str(in.Metadata.AgentID)), j.Field("hostLevel", j.Str(in.Metadata.HostLevel)), j.Field("mode", j.Str(in.Metadata.Mode)), j.Field("fallbackReason", j.Str("missing "+in.Event+" turn compression: "+in.Cause)), j.Field("uncontrolled", j.Bool(true)), j.Field("policyViolation", j.Bool(true)), j.Field("complianceStatus", j.Str("non_compliant")))
	metrics := j.Obj(j.Field("raw_bytes", j.Num(float64(raw))), j.Field("compact_bytes", j.Num(float64(raw))), j.Field("saved_bytes", j.Num(0)), j.Field("saving_ratio", j.Num(0)), j.Field("raw_tokens_estimate", j.Num(tokens)), j.Field("compact_tokens_estimate", j.Num(tokens)), j.Field("strategy", j.Str("uncontrolled-host-output")))
	packet := j.Obj(j.Field("host", j.Str(client)), j.Field("source", j.Str("agent")), j.Field("event_kind", j.Str("uncontrolled_host_output")), j.Field("refs", j.Arr()), j.Field("uncontrolled", j.Bool(true)), j.Field("safety", j.Obj(j.Field("requires_human", j.Bool(false)))), j.Field("metrics", metrics))
	return writeMetrics(in.Workspace, session, packet, "agent.uncontrolled_host_output", metadata, nil, time.Now)
}
