package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ManagedExecutionPort is exactly the accepted Execution public Go signature.
type ManagedExecutionPort interface {
	Run(context.Context, execution.TurnInput) (execution.TurnResult, error)
}

var _ ManagedExecutionPort = (*execution.Executor)(nil)

// Profiles are resolved by Execution, including permission asymmetries. Harness
// never synthesizes provider argv, unattended flags, escaping or model routing.
type HarnessProfilePort interface {
	HarnessOptions(context.Context, string) (execution.Options, error)
}
type ManagedTranscriptPort interface {
	Transcript() (stdout, stderr string)
}
type ManagedTurns struct {
	Execution        ManagedExecutionPort
	Transcript       ManagedTranscriptPort
	Profiles         HarnessProfilePort
	Compression      turn.CompressionPort
	Caller           execution.LaunchContext
	Workspace        string
	ContextWorkspace string
	Timeout          time.Duration
}

func (m *ManagedTurns) Close() error { return nil } // Execution.Run owns and joins each complete turn.
func (m *ManagedTurns) compress(ctx context.Context, in TurnInput, event, text string) (string, error) {
	workspace := m.ContextWorkspace
	if workspace == "" {
		workspace = m.Workspace
	}
	request := turn.CompressionRequest{Workspace: workspace, Session: in.Session, Agent: "aios-harness", Event: event, Text: text}
	packet, err := m.Compression.Compress(ctx, request)
	if err != nil {
		if recordErr := m.Compression.RecordUncontrolled(ctx, request, err); recordErr != nil {
			return "", recordErr
		}
		return "", fmt.Errorf("required %s failed for aios-harness: %s", event, err)
	}
	if packet.HasRefs {
		return string(packet.JSON), nil
	}
	return text, nil
}
func (m *ManagedTurns) Execute(ctx context.Context, in TurnInput) (Turn, error) {
	if m.Execution == nil || m.Profiles == nil || m.Compression == nil {
		return Turn{}, errors.New("complete managed Execution, profile and outer compression ports are required")
	}
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	timeout = min(6*time.Hour, max(time.Second, timeout))
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	prompt := IterationPrompt(in)
	providerPrompt, err := m.compress(ctx, in, "pre_send", prompt)
	if err != nil {
		return Turn{}, err
	}
	options, err := m.Profiles.HarnessOptions(ctx, in.Provider)
	if err != nil {
		return Turn{}, err
	}
	options.Workspace = m.Workspace
	options.Project = filepath.Base(m.Workspace)
	options.Goal = in.Objective
	options.Session = in.Session
	options.Prompt = providerPrompt
	options.CheckpointStatus = "running"
	options.Route = "single"
	options.MaxLogChars = "12000"
	options.Continuity = false
	if providerPrompt != prompt {
		options.Goal = "AIOS compacted solo harness objective; use the compact packet in --prompt."
	}
	run, runErr := m.Execution.Run(ctx, execution.TurnInput{Options: options, Caller: m.Caller})
	// Execution owns process/readers and returns only after its barrier. Keep
	// provider protocol and outer transcript presentation as separate channels.
	printed := run.Presentation
	if m.Transcript != nil {
		stdout, stderr := m.Transcript.Transcript()
		printed = stdout + stderr
	}
	raw := text16.TrimSpace(printed)
	intercepted, err := m.compress(context.WithoutCancel(ctx), in, "post_receive", printed)
	if err != nil {
		return Turn{}, err
	}
	if intercepted == printed {
		intercepted = raw
	}
	result := Turn{Prompt: prompt, Raw: intercepted, Fields: ParseIteration(raw)}
	// This accepted Run ABI has no termination-proof field. A rejected turn cannot
	// be converted into retryable success from a timeout/handoff projection.
	if runErr != nil {
		return Turn{}, runErr
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.Fields = map[string]any{"outcome": "infra-retry", "summary": "Provider timed out before returning a valid iteration payload.", "shouldStop": false, "failureClass": "runtime-error", "nextAction": "Retry after backoff."}
		return result, nil
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		result.Fields = map[string]any{"outcome": "stopped", "summary": "Turn aborted by operator stop signal; process tree terminated.", "shouldStop": true, "failureClass": "stop-requested"}
		return result, nil
	}
	if result.Fields != nil {
		return result, nil
	}
	result.Fields = map[string]any{"outcome": "infra-retry", "summary": "Provider output did not include a valid JSON payload for the iteration contract.", "shouldStop": false, "failureClass": "runtime-error", "nextAction": "Retry with stricter output formatting."}
	return result, nil
}

var jsonFence = regexp.MustCompile("(?is)```json\\s*([\\s\\S]*?)```")

func ParseIteration(text string) map[string]any {
	candidate := ""
	if match := jsonFence.FindStringSubmatch(text); len(match) > 1 {
		candidate = strings.TrimSpace(match[1])
	} else {
		text = strings.TrimSpace(text)
		first, last := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
		if first >= 0 && last > first {
			candidate = text[first : last+1]
		}
	}
	if candidate == "" {
		return nil
	}
	var result map[string]any
	if json.Unmarshal([]byte(candidate), &result) != nil {
		return nil
	}
	return result
}
func IterationPrompt(in TurnInput) string {
	lastOutcome, lastFailure := "none", "none"
	if s, _ := in.Summary["lastOutcome"].(string); s != "" {
		lastOutcome = s
	}
	if s, _ := in.Summary["lastFailureClass"].(string); s != "" {
		lastFailure = s
	}
	lines := []string{fmt.Sprintf("你正在执行 AIOS solo harness 的第 %d 轮。", in.Iteration), "当前目标：" + in.Objective, "上一轮连续性总结：暂无。", "Offload Canvas：暂无。", "上一轮 outcome：" + lastOutcome, "上一轮 failureClass：" + lastFailure, ""}
	if in.Bypass {
		lines = append(lines, "--- Safe-Bypass 约束（代码级封印轮）---", "本轮是操作者门前的唯一一次只读绕行 turn：", "- 只允许 steering / 分析 / 文档整理；不得执行受保护动作。", "- 不得修改交付状态；即使完成了工作也不得声称 material 进展。", "- 完成后返回 outcome=human-gate，等待操作者显式决定。", "--- End Safe-Bypass ---", "")
	}
	lines = append(lines, "请完成一轮工作后只返回一个 JSON 对象，不要输出解释文字，不要输出 Markdown。", "JSON 必须包含这些字段：", "- outcome: success|noop|blocked|infra-retry|human-gate|stopped|failed", "- stage: research|requirements|planning|development|validation|handoff", "- summary: 简短中文总结", "- evidence: string[]，列出本轮真实证据（文件、命令、截图、checkpoint 或阻塞原因）", "- keyChanges: string[]", "- keyLearnings: string[]", "- nextAction: string", "- shouldStop: boolean", "- failureClass: none|no-progress|tool-error|runtime-error|workspace-mutation|ownership-gate|safety-gate|stop-requested", "", "规则：", "- 如果已完成目标或本轮不应继续，shouldStop=true。", "- 如果需要人工介入，outcome=human-gate。", "- 如果只是 CLI/网络/超时等基础设施问题，outcome=infra-retry。", "- 如果没有安全的下一步推进但可以之后继续，outcome=blocked, failureClass=no-progress。")
	return strings.Join(lines, "\n")
}
