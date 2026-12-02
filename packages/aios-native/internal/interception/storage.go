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

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type rawRef struct {
	id, hash string
	bytes    int
}

func (r *rawRef) pointer() p.Value {
	return p.Obj(p.Field("ref_id", p.Str(r.id)), p.Field("kind", p.Str("raw")), p.Field("sha256", p.Str(r.hash)), p.Field("bytes", p.Num(float64(r.bytes))))
}
func sanitize(s string) string {
	if s == "" {
		s = "default"
	}
	runes := []rune(s)
	if len(runes) > 128 {
		runes = runes[:128]
	}
	for i, c := range runes {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			runes[i] = '_'
		}
	}
	return string(runes)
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
	raw := strings.TrimSpace(os.Getenv("AIOS_PROJECT_STATE_DIR"))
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
func writeRef(workspace, session string, host p.Value, kind, source, raw, command, tool string, cwd p.Value, strategy string, now func() time.Time) (*rawRef, error) {
	root, err := StateRoot(workspace)
	if err != nil {
		return nil, err
	}
	root = filepath.Join(root, "interception", "refs", sanitize(session))
	if err = os.MkdirAll(root, 0777); err != nil {
		return nil, err
	}
	body := []byte(raw)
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
	meta := p.Obj(p.Field("ref_id", p.Str(id)), p.Field("session_id", p.Str(sanitize(session))), p.Field("host", host),
		p.Field("kind", p.Str(kind)), p.Field("source", p.Str(source)), p.Field("command", p.Str(command)), p.Field("tool", p.Str(tool)),
		p.Field("cwd", cwd), p.Field("created_at", p.Str(iso(now))), p.Field("ttl_days", p.Num(30)), p.Field("raw_bytes", p.Num(float64(len(body)))),
		p.Field("sha256", p.Str(hash)), p.Field("redaction_status", p.Str("not_scanned")), p.Field("contains_secret_signal", p.Bool(false)),
		p.Field("privacy_level", p.Str("unknown")), p.Field("strategy", p.Str(strategy)))
	encoded, err := p.Stringify(meta, 2)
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
func writeMetrics(workspace, session string, pkt p.Value, kind string, m p.Value, ref *rawRef, now func() time.Time) error {
	root, err := StateRoot(workspace)
	if err != nil {
		return err
	}
	file := filepath.Join(root, "interception", "metrics", sanitize(session)+".jsonl")
	if err = os.MkdirAll(filepath.Dir(file), 0777); err != nil {
		return err
	}
	refs := pkt.Get("refs")
	first := p.Value{}
	if len(refs.Items) > 0 {
		first = refs.Items[0].Get("ref_id")
	}
	refID := p.Str("")
	if ref != nil {
		refID = p.Str(ref.id)
	}
	metric := pkt.Get("metrics")
	record := p.Obj(p.Field("ts", p.Str(iso(now))), p.Field("session_id", p.Str(session)), p.Field("host", pkt.Get("host")), p.Field("source", pkt.Get("source")), p.Field("kind", p.Str(kind)),
		p.Field("event_kind", p.First(m.Get("eventKind"), pkt.Get("event_kind"), p.Str(event(kind)))),
		p.Field("client_id", p.First(m.Get("clientId"), pkt.Get("client_id"), pkt.Get("host"))), p.Field("agent_id", p.First(m.Get("agentId"), pkt.Get("agent_id"), p.Str(""))),
		p.Field("host_level", p.First(m.Get("hostLevel"), pkt.Get("host_level"), p.Str(""))), p.Field("layer", p.First(m.Get("layer"), pkt.Get("layer"), p.Str("refs"))),
		p.Field("mode", p.First(m.Get("mode"), pkt.Get("mode"), p.Str(""))), p.Field("fallback_reason", p.First(m.Get("fallbackReason"), pkt.Get("fallback_reason"), p.Str(""))),
		p.Field("uncontrolled", p.Bool(isTrue(m.Get("uncontrolled")) || isTrue(pkt.Get("uncontrolled")))),
		p.Field("policy_violation", p.Bool(isTrue(m.Get("policyViolation")) || isTrue(pkt.Get("policy_violation")))),
		p.Field("compliance_status", p.First(m.Get("complianceStatus"), pkt.Get("compliance_status"), p.Str(""))), p.Field("ref_id", p.First(first, refID, p.Str(""))))
	for _, k := range []string{"raw_bytes", "compact_bytes", "saved_bytes", "saving_ratio", "strategy", "raw_tokens_estimate", "compact_tokens_estimate"} {
		record.Set(k, metric.Get(k))
	}
	record.Set("refs_count", p.Num(float64(len(refs.Items))))
	record.Set("safety_requires_human", p.Bool(isTrue(pkt.Get("safety").Get("requires_human"))))
	record.Set("raw_contains_sentinel", p.Bool(false))
	b, err := p.Stringify(record, 0)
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
	client := strings.TrimSpace(in.ClientID)
	if client == "" {
		return errUncontrolledClientRequired
	}
	session := in.Session
	if session == "" {
		session = "default"
	}
	raw := len(in.Text)
	tokens := math.Ceil(float64(raw) / 4)
	metadata := p.Obj(p.Field("eventKind", p.Str("uncontrolled_host_output")), p.Field("clientId", p.Str(client)), p.Field("agentId", p.Str(in.Metadata.AgentID)), p.Field("hostLevel", p.Str(in.Metadata.HostLevel)), p.Field("mode", p.Str(in.Metadata.Mode)), p.Field("fallbackReason", p.Str("missing "+in.Event+" turn compression: "+in.Cause)), p.Field("uncontrolled", p.Bool(true)), p.Field("policyViolation", p.Bool(true)), p.Field("complianceStatus", p.Str("non_compliant")))
	metrics := p.Obj(p.Field("raw_bytes", p.Num(float64(raw))), p.Field("compact_bytes", p.Num(float64(raw))), p.Field("saved_bytes", p.Num(0)), p.Field("saving_ratio", p.Num(0)), p.Field("raw_tokens_estimate", p.Num(tokens)), p.Field("compact_tokens_estimate", p.Num(tokens)), p.Field("strategy", p.Str("uncontrolled-host-output")))
	packet := p.Obj(p.Field("host", p.Str(client)), p.Field("source", p.Str("agent")), p.Field("event_kind", p.Str("uncontrolled_host_output")), p.Field("refs", p.Arr()), p.Field("uncontrolled", p.Bool(true)), p.Field("safety", p.Obj(p.Field("requires_human", p.Bool(false)))), p.Field("metrics", metrics))
	return writeMetrics(in.Workspace, session, packet, "agent.uncontrolled_host_output", metadata, nil, time.Now)
}
