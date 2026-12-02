// Package hooks adapts declared turn metadata to the canonical interception engine.
package hooks

import (
	"context"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/interception"
)

type Native struct{ Level, AgentID, CWD string }

func (h Native) Compress(ctx context.Context, in turn.CompressionRequest) (turn.CompressionResult, error) {
	if in.Event != "pre_send" && in.Event != "post_receive" {
		return turn.CompressionResult{}, fmt.Errorf("unsupported turn event: %s", in.Event)
	}
	cwd := h.CWD
	if cwd == "" {
		cwd = in.Workspace
	}
	metadata := p.Obj(p.Field("eventKind", p.Str(in.Event)), p.Field("clientId", p.Str(in.Agent)), p.Field("agentId", p.Str(h.AgentID)), p.Field("hostLevel", p.Str(h.Level)), p.Field("mode", p.Str("tight")), p.Field("uncontrolled", p.Bool(false)))
	request := p.Obj(p.Field("kind", p.Str("agent."+in.Event)), p.Field("host", p.Str(in.Agent)), p.Field("sessionId", p.Str(in.Session)), p.Field("cwd", p.Str(cwd)), p.Field("payload", p.Obj(p.Field("stdout", p.Str(in.Text)), p.Field("stderr", p.Str("")), p.Field("exitCode", p.Num(0)), p.Field("command", p.Str("agent."+in.Event)), p.Field("toolName", p.Str("aios-turn-gateway")))), p.Field("capabilities", p.Obj(p.Field("targetLevel", p.Str(h.Level)), p.Field("effectiveLevel", p.Str(h.Level)))), p.Field("metadata", metadata))
	config := interception.Config{WorkspaceRoot: in.Workspace, Metrics: true}
	if in.Event == "pre_send" {
		config.Thresholds = p.Obj(p.Field("maxKeyLines", p.Num(24)))
	}
	raw, err := request.RawJSON()
	if err != nil {
		return turn.CompressionResult{}, err
	}
	packet, err := interception.New(config).Intercept(ctx, raw)
	if err != nil {
		return turn.CompressionResult{}, err
	}
	if packet.Get("type").Text != "aios.compact_packet" {
		return turn.CompressionResult{}, fmt.Errorf("compression hook did not return an AIOS compact packet")
	}
	encoded, err := p.Stringify(packet, 2)
	return turn.CompressionResult{JSON: encoded, HasRefs: len(packet.Get("refs").Items) > 0}, err
}
func (h Native) RecordUncontrolled(ctx context.Context, in turn.CompressionRequest, cause error) error {
	return interception.RecordUncontrolledTurnWithMetadata(ctx, interception.UncontrolledTurnRequest{
		Workspace: in.Workspace, Session: in.Session, ClientID: in.Agent,
		Event: in.Event, Text: in.Text, Cause: cause.Error(),
		Metadata: interception.TurnAuditMetadata{HostLevel: h.Level, AgentID: h.AgentID, Mode: "tight"},
	})
}
