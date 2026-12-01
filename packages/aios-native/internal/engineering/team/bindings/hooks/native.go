// Package hooks adapts declared turn metadata to the canonical interception engine.
package hooks

import (
	"context"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/interception"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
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
	metadata := j.Obj(j.Field("eventKind", j.Str(in.Event)), j.Field("clientId", j.Str(in.Agent)), j.Field("agentId", j.Str(h.AgentID)), j.Field("hostLevel", j.Str(h.Level)), j.Field("mode", j.Str("tight")), j.Field("uncontrolled", j.Bool(false)))
	request := j.Obj(j.Field("kind", j.Str("agent."+in.Event)), j.Field("host", j.Str(in.Agent)), j.Field("sessionId", j.Str(in.Session)), j.Field("cwd", j.Str(cwd)), j.Field("payload", j.Obj(j.Field("stdout", j.Str(in.Text)), j.Field("stderr", j.Str("")), j.Field("exitCode", j.Num(0)), j.Field("command", j.Str("agent."+in.Event)), j.Field("toolName", j.Str("aios-turn-gateway")))), j.Field("capabilities", j.Obj(j.Field("targetLevel", j.Str(h.Level)), j.Field("effectiveLevel", j.Str(h.Level)))), j.Field("metadata", metadata))
	config := interception.Config{WorkspaceRoot: in.Workspace, Metrics: true}
	if in.Event == "pre_send" {
		config.Thresholds = j.Obj(j.Field("maxKeyLines", j.Num(24)))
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
	encoded, err := j.Stringify(packet, 2)
	return turn.CompressionResult{JSON: encoded, HasRefs: len(packet.Get("refs").Items) > 0}, err
}
func (h Native) RecordUncontrolled(ctx context.Context, in turn.CompressionRequest, cause error) error {
	return interception.RecordUncontrolledTurnWithMetadata(ctx, interception.UncontrolledTurnRequest{
		Workspace: in.Workspace, Session: in.Session, ClientID: in.Agent,
		Event: in.Event, Text: in.Text, Cause: cause.Error(),
		Metadata: interception.TurnAuditMetadata{HostLevel: h.Level, AgentID: h.AgentID, Mode: "tight"},
	})
}
