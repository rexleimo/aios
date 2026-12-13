import { beginCodexDelivery, reportDelivery, codexRuntimeEnv, codexExecRoot } from '../../../clients/rex-harness/codex-run.mjs';
import { getClientCommandName, resolveClientFromRuntimeId } from '../../clients/registry.mjs';
import { classifyChannelEvidence } from '../../../tooling/model-router/routing/availability.mjs';
import { ROOT_DIR, parsePositiveInteger, runCommand, runCommandWithInput } from '../context/common.mjs';
import { buildCodexMcpDisableArgs, buildRouteRuntimeEnv, buildCtxAgentRoutePreview, buildHarnessRoutePreview, normalizeOrchestrateBlueprint, normalizeRouteExecutionMode, normalizeRouteMode, resolveHarnessRouteProviderForAgent, resolveRoutedSubagentClient } from '../routing/routes.mjs';
import { buildOpenCodePrompt } from '../context/opencode-context.mjs';
import { buildOpenCodeStrictAgentArgs } from '../../../clients/opencode/strict-primary-agent.mjs';
import { detectOpenCodeCliGeneration } from '../../../clients/opencode/cli-generation.mjs';
import { parsePiJsonStream } from '../../../clients/pi/json-stream.mjs';

const PENDING_SMOKE_ONE_SHOT_AGENTS = new Set([]);

export function classifyOneShotFailure(detail) {
  if (!detail) return undefined;
  const normalized = String(detail).toLowerCase();
  if (normalized.includes('timeout') || normalized.includes('timed out')) return 'timeout';
  if (normalized.includes('rate limit') || normalized.includes('too many requests')) return 'rate-limit';
  if (normalized.includes('auth') || normalized.includes('login')) return 'auth';
  if (normalized.includes('network') || normalized.includes('enotfound') || normalized.includes('econn')) return 'network';
  // 中文注释：通道级故障（SKU 未绑定 / 渠道无上游 / 响应截断）单独成类，
  // 它既不是 agent 的锅，也不该被当成一次性网络抖动重试掉。
  const channelEvidence = classifyChannelEvidence(detail);
  if (channelEvidence) return channelEvidence;
  // 上游端点自身报错（隧道失效/网关抖动）会以 HTML 错误页返回，属于传输层问题，
  // 不能退化成 tool —— 否则 team 侧把基础设施故障当成 agent 用错工具去归因。
  if (normalized.includes('permission') || normalized.includes('denied')) return 'permission';
  return 'tool';
}

function commandForRuntime(agent) {
  const client = resolveClientFromRuntimeId(agent);
  if (!client) {
    throw new Error(`Unsupported one-shot agent: ${agent}`);
  }
  return getClientCommandName(client);
}

function runBufferedCommand(command, args) {
  const result = runCommand(command, args);
  const protocolOutput = String(result.stdout || '');
  const diagnostics = String(result.stderr || '');
  return {
    output: `${protocolOutput}${diagnostics}`,
    protocolOutput,
    diagnostics,
    exitCode: result.status ?? 1,
  };
}

export function buildCodexOneShotArgs({ configArgs = buildCodexMcpDisableArgs(process.env), extraArgs = [] } = {}) {
  return ['exec', ...configArgs, ...extraArgs, '-'];
}

function runCodexOneShot(prompt, extraArgs = [], { workspaceRoot = process.cwd(), capabilityCommand, request = prompt } = {}) {
  const guard = capabilityCommand ? null : beginCodexDelivery(codexExecRoot(workspaceRoot, extraArgs), extraArgs, request);
  if (guard?.blocked) {
    const delivery = reportDelivery(guard, 1);
    return { output: delivery.reason, protocolOutput: '', diagnostics: delivery.reason, exitCode: 1, delivery };
  }
  if (guard?.warning) console.error('[aios] ' + guard.warning);
  const cmd = commandForRuntime('codex-cli');
  const args = buildCodexOneShotArgs({ extraArgs: [...(guard?.config || []), ...extraArgs] });
  const result = runCommandWithInput(cmd, args, prompt, { cwd: workspaceRoot, env: codexRuntimeEnv() });
  const delivery = reportDelivery(guard, result.status ?? 1);
  const protocolOutput = String(result.stdout || '');
  const diagnostics = String(result.stderr || '');
  return {
    output: `${protocolOutput}${diagnostics}`,
    protocolOutput,
    diagnostics,
    exitCode: delivery.exitCode,
    ...(guard ? { delivery } : {}),
  };
}

const ONE_SHOT_HANDLERS = {
  'claude-code': ({ prompt, extraArgs }) => runBufferedCommand(
    commandForRuntime('claude-code'),
    ['--print', prompt, ...extraArgs]
  ),
  'gemini-cli': ({ prompt, extraArgs }) => runBufferedCommand(
    commandForRuntime('gemini-cli'),
    ['-p', prompt, ...extraArgs]
  ),
  'codex-cli': ({ prompt, extraArgs, options }) => runCodexOneShot(prompt, extraArgs, options),
  'opencode-cli': ({ prompt, extraArgs }) => {
    const cmd = commandForRuntime('opencode-cli');
    const generation = detectOpenCodeCliGeneration(cmd, process.env);
    return runBufferedCommand(
      cmd,
      ['run', ...buildOpenCodeStrictAgentArgs(extraArgs, process.env, { generation, mode: 'run' }), buildOpenCodePrompt({ prompt })]
    );
  },
  'grok-build': ({ prompt, extraArgs }) => runBufferedCommand(
    commandForRuntime('grok-build'),
    ['--always-approve', '-p', prompt, ...extraArgs]
  ),
  // WorkBuddy / CodeBuddy CLI: `-p` prints the response and exits (non-interactive).
  'workbuddy-agent': ({ prompt, extraArgs }) => runBufferedCommand(
    commandForRuntime('workbuddy-agent'),
    ['-p', prompt, ...extraArgs]
  ),
  // Pi coding agent: `-p` prints the response and exits (non-interactive).
  // No approval flags upstream (no permission popups); project trust per run via extraArgs `-a`.
  // `--no-session` is deliberate: an AIOS worker is a fresh, stateless turn. Without it pi
  // persists a session file per call, which both accumulates state on disk and leaves a
  // `--continue` target that a later run could pick up by accident.
  // `--mode json` is deliberate too: it carries facts text mode drops (final assistant
  // text, tool calls, usage, stop reason). Text consumers still read `output`; the parsed
  // stream rides along as `structured` and is optional for every caller.
  'pi-coding-agent': ({ prompt, extraArgs }) => {
    const result = runBufferedCommand(
      commandForRuntime('pi-coding-agent'),
      ['-p', '--no-session', '--mode', 'json', prompt, ...extraArgs]
    );
    const structured = parsePiJsonStream(result.protocolOutput || '');
    return {
      ...result,
      output: structured.assistantText || result.output,
      structured,
    };
  },
  // ZCode bundled CLI: `-p` runs a positional prompt headless; yolo permission
  // mode is the documented headless default and passed explicitly.
  'zcode-cli': ({ prompt, extraArgs }) => runBufferedCommand(
    commandForRuntime('zcode-cli'),
    ['--mode', 'yolo', '-p', prompt, ...extraArgs]
  ),
  // Qoder CLI: `-p` prints the response headless; --yolo skips permission
  // prompts (official CLI docs). Model is account-bound (/model is interactive).
  'qoder-cli': ({ prompt, extraArgs }) => runBufferedCommand(
    commandForRuntime('qoder-cli'),
    ['--yolo', '-p', prompt, ...extraArgs]
  ),
};

// Exported for tests only: lets verification assert handlers are registered
// even while the pending-smoke short-circuit still blocks live execution.
export const ONE_SHOT_HANDLERS_FOR_TEST = ONE_SHOT_HANDLERS;

export function runOneShotAgent(agent, prompt, extraArgs, options = {}) {
  if (PENDING_SMOKE_ONE_SHOT_AGENTS.has(agent)) {
    return {
      output: `${agent} is pending-smoke: live one-shot execution is blocked until CLI arguments, MCP config, and unattended smoke evidence are verified.\n`,
      protocolOutput: '',
      diagnostics: `${agent} is pending-smoke`,
      exitCode: 1,
    };
  }
  const handler = ONE_SHOT_HANDLERS[agent];
  if (!handler) {
    return {
      output: `${agent} is unsupported for one-shot execution; no verified handler is registered.\n`,
      protocolOutput: '',
      diagnostics: `${agent} is unsupported for one-shot execution`,
      exitCode: 1,
    };
  }
  return handler({ prompt, extraArgs, options });
}

export function buildRoutedCommandSpec({
  workspaceRoot = process.cwd(), project = '', agent = 'codex-cli', routeMode = 'team', routeExecutionMode = 'dry-run', teamProvider = 'auto',
  teamWorkers = 3, harnessProvider = 'auto', harnessMaxIterations = 8, blueprint = 'feature', taskPrompt = '', sessionId = '',
} = {}) {
  const executionMode = normalizeRouteExecutionMode(routeExecutionMode);
  const effectiveRoute = normalizeRouteMode(routeMode);
  const effectivePrompt = String(taskPrompt || '').trim();
  const { env: commandEnv, provider } = buildRouteRuntimeEnv({ agent, teamProvider, teamWorkers, executionMode });
  const workers = parsePositiveInteger(teamWorkers, 3);

  if (effectiveRoute === 'team') {
    return { command: process.execPath, args: [], env: commandEnv, cwd: workspaceRoot, preview: buildCtxAgentRoutePreview({ agent, workspaceRoot, project, sessionId, routeMode: 'team', executionMode, teamProvider: provider, teamWorkers: workers, taskPrompt: effectivePrompt }), provider, workers, executionMode, routeMode: effectiveRoute };
  }
  if (effectiveRoute === 'subagent') {
    const effectiveBlueprint = normalizeOrchestrateBlueprint(blueprint);
    const subagentClient = resolveRoutedSubagentClient({ agent, teamProvider: provider, env: process.env });
    return { command: process.execPath, args: [], env: commandEnv, cwd: workspaceRoot, preview: buildCtxAgentRoutePreview({ agent: subagentClient, workspaceRoot, project, sessionId, routeMode: 'subagent', executionMode, teamProvider: provider, teamWorkers: workers, blueprint: effectiveBlueprint, taskPrompt: effectivePrompt }), provider, workers, executionMode, routeMode: effectiveRoute, blueprint: effectiveBlueprint };
  }
  if (effectiveRoute === 'harness') {
    const resolvedProvider = resolveHarnessRouteProviderForAgent({ agent, harnessProvider });
    return { command: process.execPath, args: [], env: commandEnv, cwd: workspaceRoot, preview: buildHarnessRoutePreview({ workspaceRoot, sessionId, provider: resolvedProvider, taskPrompt: effectivePrompt, maxIterations: harnessMaxIterations }), provider: resolvedProvider, workers, executionMode, routeMode: effectiveRoute, harnessMaxIterations: parsePositiveInteger(harnessMaxIterations, 8) };
  }
  throw new Error(`Unsupported routed mode: ${effectiveRoute}`);
}

function createBufferedIo(outputChunks) {
  return {
    log: (...parts) => outputChunks.push(parts.join(' ')),
    warn: (...parts) => outputChunks.push(parts.join(' ')),
    error: (...parts) => outputChunks.push(parts.join(' ')),
  };
}

function formatRoutedOutput(spec, commandOutput) {
  const lines = [`[ctx-agent route] mode=${spec.routeMode} execute=${spec.executionMode}`, `Command: ${spec.preview}`];
  if (commandOutput) lines.push(commandOutput);
  return `${lines.join('\n')}\n`;
}

export async function runRoutedOneShotTask(options = {}) {
  const spec = buildRoutedCommandSpec(options);
  const outputChunks = [];
  const io = createBufferedIo(outputChunks);

  if (spec.routeMode === 'harness') {
    const { runHarnessCommand } = await import('../../../execution/lifecycle/run/harness.mjs');
    const result = await runHarnessCommand({
      subcommand: 'run', objective: String(options.taskPrompt || '').trim(), sessionId: String(options.sessionId || '').trim(),
      provider: spec.provider, profile: 'standard', worktree: true, baseRef: 'HEAD', maxIterations: spec.harnessMaxIterations,
      lifecycleHooks: true, dryRun: spec.executionMode !== 'live', json: true,
    }, { rootDir: options.workspaceRoot || process.cwd(), aiosRootDir: ROOT_DIR, io });
    return { output: formatRoutedOutput(spec, outputChunks.join('\n').trim()), exitCode: result.exitCode ?? 1, preview: spec.preview, routeMode: spec.routeMode, executionMode: spec.executionMode };
  }

  const { runOrchestrate } = await import('../../../execution/lifecycle/run/orchestrate.mjs');
  const useGroupChat = spec.routeMode === 'team' && spec.executionMode === 'live';
  const rootDir = options.workspaceRoot || process.cwd();
  const taskTitle = String(options.taskPrompt || '').trim();
  const planPath = String(options.planPath || '').trim();
  if (!planPath && spec.executionMode === 'live') {
    return {
      output: formatRoutedOutput(spec, '[workflow] live routed execution requires a persisted policy plan.'),
      exitCode: 1,
      preview: spec.preview,
      routeMode: spec.routeMode,
      executionMode: spec.executionMode,
    };
  }
  const result = await runOrchestrate({
    blueprint: spec.routeMode === 'subagent' ? spec.blueprint : options.blueprint,
    taskTitle,
    contextSummary: '',
    planPath,
    sessionId: String(options.sessionId || '').trim(),
    dispatchMode: 'local',
    executionMode: spec.executionMode,
    preflightMode: 'auto',
    format: 'json',
  }, { rootDir, env: spec.env, io, runtimeId: useGroupChat ? 'groupchat-runtime' : '' });
  return { output: formatRoutedOutput(spec, outputChunks.join('\n').trim()), exitCode: result.exitCode ?? 1, preview: spec.preview, routeMode: spec.routeMode, executionMode: spec.executionMode };
}
