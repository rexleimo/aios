import { beginCodexDelivery, codexRuntimeEnv, reportDelivery } from '../../../../../clients/rex-harness/codex-run.mjs';
import { commandExists } from '../../../../../foundation/platform/process.mjs';
import { buildOneShotInvocation } from '../../subagent-clients/one-shot.mjs';
import { runClientInvocation } from '../../subagent-clients/invocation-runner.mjs';

import { CLIENT_COMMAND, SUBAGENT_CODEX_DISABLE_MCP_ENV, SUBAGENT_CODEX_UNATTENDED_ENV } from '../state/constants.mjs';
import {
  buildClaudeUnattendedArgs,
  buildCodexConfigArgs,
  buildCodexUnattendedArgs,
  buildGeminiUnattendedArgs,
  buildGrokUnattendedArgs,
  buildRoutedExtraArgs,
} from '../context/client-args.mjs';
import { normalizeText, parseBooleanEnv } from '../context/text.mjs';

const PENDING_SMOKE_SUBAGENT_CLIENTS = new Set([]);

function buildRuntimeInvocation({ clientId, systemPrompt, userPrompt, env, codexOutput, modelRouting, guard }) {
  const systemText = normalizeText(systemPrompt);
  const promptText = normalizeText(userPrompt);
  const routedExtraArgs = buildRoutedExtraArgs(clientId, modelRouting, env);
  const invocation = buildOneShotInvocation({
    clientId,
    systemText,
    promptText,
    routedExtraArgs,
    env,
    codexOutput,
    adapters: {
      buildClaudeUnattendedArgs,
      buildGeminiUnattendedArgs,
      buildCodexConfigArgs: env => [...(guard?.config || []), ...buildCodexConfigArgs(env)],
      buildCodexUnattendedArgs: env => {
        if (!guard) return buildCodexUnattendedArgs(env);
        return parseBooleanEnv(env[SUBAGENT_CODEX_UNATTENDED_ENV], true) ? ['--approve-for-me'] : [];
      },
      buildGrokUnattendedArgs,
    },
  });
  return { invocation, routedExtraArgs };
}

export async function runOneShot(clientId, {
  systemPrompt,
  userPrompt,
  timeoutMs,
  env,
  io = null,
  cwd = null,
  codexOutput = null,
  modelRouting = null,
  standaloneDelivery = false,
}) {
  if (PENDING_SMOKE_SUBAGENT_CLIENTS.has(clientId)) {
    return {
      exitCode: 1,
      stdout: '',
      stderr: '',
      error: `${clientId} is pending-smoke: live subagent execution is blocked until CLI arguments, MCP config, and unattended smoke evidence are verified.`,
    };
  }

  const command = CLIENT_COMMAND[clientId];
  if (!command) {
    return { exitCode: 1, stdout: '', stderr: '', error: `Unsupported subagent client: ${clientId}` };
  }

  if (!commandExists(command, { env })) {
    return { exitCode: 127, stdout: '', stderr: '', error: `Command not found: ${command}` };
  }

  const guard = clientId === 'codex-cli' && cwd && standaloneDelivery ? beginCodexDelivery(cwd) : null;
  if (guard?.blocked) return { exitCode: 1, error: guard.reason, stdout: '', stderr: guard.reason };
  if (guard) {
    env = codexRuntimeEnv(env);
    // 默认保留工作流服务，尊重显式关闭。使用客户端的内置审批，不撤销沙箱。
    env[SUBAGENT_CODEX_DISABLE_MCP_ENV] ??= '0';
    if (parseBooleanEnv(env[SUBAGENT_CODEX_DISABLE_MCP_ENV], false)) {
      io?.log?.('[aios] Codex MCP disabled. Git edits require a Rex review.');
    }
  }
  const { invocation, routedExtraArgs } = buildRuntimeInvocation({
    clientId,
    systemPrompt,
    userPrompt,
    env,
    codexOutput,
    modelRouting, guard,
  });
  if (!invocation) {
    return { exitCode: 1, stdout: '', stderr: '', error: `Unsupported subagent client: ${clientId}` };
  }

  if (guard && !invocation.codexUnattendedArgs.length) io?.log?.('[aios] ' + guard.warning);
  const result = await runClientInvocation(command, invocation, { env, timeoutMs, cwd, io, codexOutput, routedExtraArgs });
  const delivery = guard && reportDelivery(guard, result.exitCode, io || console);
  return {
    ...result,
    ...(delivery ? { delivery, exitCode: delivery.exitCode, error: delivery.reason || result.error } : {}),
    // Evidence must name the final argv that produced this runner result.
    managedInvocation: {
      runner: 'aios.harness.one-shot.v1',
      command,
      args: [...(result.executedArgs || [])],
    },
  };
}
