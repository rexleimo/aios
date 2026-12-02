package adapters

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/interception"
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
	metadata := map[string]any{
		"eventKind":    in.Event,
		"clientId":     in.Agent,
		"agentId":      "",
		"hostLevel":    level,
		"mode":         "tight",
		"uncontrolled": false,
	}
	request := map[string]any{
		"kind":      "agent." + in.Event,
		"host":      in.Agent,
		"sessionId": in.Session,
		"cwd":       in.Workspace,
		"payload": map[string]any{
			"stdout":   in.Text,
			"stderr":   "",
			"exitCode": 0,
			"command":  "agent." + in.Event,
			"toolName": "aios-turn-gateway",
		},
		"capabilities": map[string]any{
			"targetLevel":    level,
			"effectiveLevel": level,
		},
		"metadata": metadata,
	}
	cfg := interception.Config{WorkspaceRoot: in.Workspace, Metrics: true}
	if in.Event == "pre_send" {
		num := cfg.Thresholds
		num.Kind = 3 // jsonvalue.Number until internal/interception drops jsonvalue
		num.Num = 24
		cfg.Thresholds.Kind = 6 // jsonvalue.Object
		cfg.Thresholds.Set("maxKeyLines", num)
	}
	engine := interception.New(cfg)
	raw, err := json.Marshal(request)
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
	encoded, err := json.MarshalIndent(packet, "", "  ")
	return turn.CompressionResult{JSON: encoded, HasRefs: len(packet.Get("refs").Items) > 0}, err
}
func (Compression) RecordUncontrolled(ctx context.Context, in turn.CompressionRequest, cause error) error {
	return interception.RecordUncontrolledTurn(ctx, in.Workspace, in.Session, in.Agent, in.Event, in.Text, cause.Error())
}
