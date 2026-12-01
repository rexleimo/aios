package adapters

import (
	"context"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/interception"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Compression struct{}

func (Compression) Compress(ctx context.Context, in turn.CompressionRequest) (turn.CompressionResult, error) {
	level := in.HostLevel
	if level == "" {
		level = "L2"
	}
	if level != "L2" && level != "L3" {
		return turn.CompressionResult{}, fmt.Errorf("unsupported execution host level: %s", level)
	}
	metadata := j.Obj(j.Field("eventKind", j.Str(in.Event)), j.Field("clientId", j.Str(in.Agent)), j.Field("agentId", j.Str("")), j.Field("hostLevel", j.Str(level)), j.Field("mode", j.Str("tight")), j.Field("uncontrolled", j.Bool(false)))
	request := j.Obj(j.Field("kind", j.Str("agent."+in.Event)), j.Field("host", j.Str(in.Agent)), j.Field("sessionId", j.Str(in.Session)), j.Field("cwd", j.Str(in.Workspace)),
		j.Field("payload", j.Obj(j.Field("stdout", j.Str(in.Text)), j.Field("stderr", j.Str("")), j.Field("exitCode", j.Num(0)), j.Field("command", j.Str("agent."+in.Event)), j.Field("toolName", j.Str("aios-turn-gateway")))),
		j.Field("capabilities", j.Obj(j.Field("targetLevel", j.Str(level)), j.Field("effectiveLevel", j.Str(level)))), j.Field("metadata", metadata))
	thresholds := j.Value{}
	if in.Event == "pre_send" {
		thresholds = j.Obj(j.Field("maxKeyLines", j.Num(24)))
	}
	engine := interception.New(interception.Config{WorkspaceRoot: in.Workspace, Thresholds: thresholds, Metrics: true})
	raw, err := request.RawJSON()
	if err != nil {
		return turn.CompressionResult{}, err
	}
	packet, err := engine.Intercept(ctx, raw)
	if err != nil {
		return turn.CompressionResult{}, err
	}
	if packet.Get("type").Text != "aios.compact_packet" {
		return turn.CompressionResult{}, fmt.Errorf("compression hook did not return an AIOS compact packet")
	}
	encoded, err := j.Stringify(packet, 2)
	return turn.CompressionResult{JSON: encoded, HasRefs: len(packet.Get("refs").Items) > 0}, err
}
func (Compression) RecordUncontrolled(ctx context.Context, in turn.CompressionRequest, cause error) error {
	return interception.RecordUncontrolledTurn(ctx, in.Workspace, in.Session, in.Agent, in.Event, in.Text, cause.Error())
}
