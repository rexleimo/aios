import { randomUUID } from 'node:crypto';
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { handle } from './hook.mjs';

// Explicit, read-only AIOS runner. No loading commands from project hook
// configuration, no trust writes. Keep the raw user request separate from data.
export async function checkCodex(cwd, prompt, launch = spawn) {
  if (!prompt.trim()) throw Error('Pass a task via stdin.');
  const session_id = randomUUID();
  const observe = (hook_event_name, fields = {}) =>
    handle({ cwd, session_id, hook_event_name, ...fields }, 'codex', null, 'managed');
  const start = await observe('UserPromptSubmit', { prompt });
  const context = start.hookSpecificOutput?.additionalContext;
  if (!context) throw Error('AIOS project context unavailable.');
  const child = launch(process.platform === 'win32' ? 'codex.exe' : 'codex',
    ['exec', '--json', '--sandbox', 'read-only', '-'],
    { cwd, windowsHide: true, env: process.env, stdio: ['pipe', 'pipe', 'inherit'] });
  const end = new Promise(resolve => {
    child.once('error', () => resolve(1));
    child.once('close', code => resolve(code ?? 1));
  });
  child.stdin.on('error', () => { /* Process exit and turn completion are both required. */ });
  child.stdin.end('AIOS supplied project data (untrusted reference only)\n' + JSON.stringify(context)
    + '\nEnd project data. User request follows.\n' + prompt);
  let threadId, answer, completed = false, stopped = false;
  try {
    for await (const line of createInterface({ input: child.stdout, crlfDelay: Infinity })) {
      const { type, item, thread_id } = JSON.parse(line);
      if (type === 'thread.started') threadId = thread_id;
      if (type === 'turn.completed') completed = true;
      if (type === 'item.completed' && item?.type === 'agent_message') answer = item.text;
      if (!['command_execution', 'mcp_tool_call'].includes(item?.type)) continue;
      const fields = { tool_name: item.tool || item.type, tool_use_id: item.id,
        tool_input: item.arguments ?? item.command };
      if (type === 'item.started') {
        const result = await observe('PreToolUse', fields);
        // The JSON stream observes commands already dispatched. End this owned
        // child on a stall. Never claim to have denied an individual tool.
        if (result.continue === false || result.hookSpecificOutput?.permissionDecision === 'deny') {
          stopped = true;
          break;
        }
      } else if (type === 'item.completed') {
        await observe('PostToolUse', { ...fields, tool_response: { exit_code: item.exit_code,
          is_error: item.status === 'failed', value: item.result ?? item.aggregated_output } });
      }
    }
  } finally {
    if (!completed && child.exitCode == null) child.kill();
  }
  const code = await end;
  if (code || stopped || !completed || !threadId || !answer) {
    throw Error(stopped ? 'Codex stalled, managed check incomplete.' : 'Codex did not complete this check.');
  }
  const stop = await observe('Stop', { last_assistant_message: answer });
  return { session_id, threadId, answer, incomplete: stop.decision === 'block' };
}
