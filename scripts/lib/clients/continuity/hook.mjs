import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { randomUUID } from 'node:crypto';
import { digest, recall } from './context.mjs';
import { checkTable, verify } from './evidence.mjs';
import { desktopTask } from './desktop.mjs';
import { prepareAnchor } from './reanchor.mjs';
import { normalizeHandoffPacket, renderHandoffInjection } from '../../memory/contextdb/runtime/handoff.mjs';

const installation = fileURLToPath(new URL('../../../../', import.meta.url));

function captureStream() {
  return { text: '', write(chunk) { this.text += String(chunk); } };
}

function hasHandoffSessions(root) {
  try {
    return fs.statSync(path.join(root, '.aios', 'context-db', 'sessions')).isDirectory();
  } catch {
    return false;
  }
}

async function claimHandoffContext(root, sessionId) {
  if (!sessionId) return '';
  try {
    const { runNativeContextDbCommand } = await import('../../tooling/cli/dispatch/workflow.mjs');
    const stdout = captureStream();
    const stderr = captureStream();
    const result = runNativeContextDbCommand(
      ['handoff:claim-latest', '--receiving-session', sessionId, '--receiving-cwd', root],
      { rootDir: installation, projectRoot: root, stdout, stderr }
    );
    if (result.exitCode !== 0) return '';
    const payload = JSON.parse(stdout.text);
    if (!payload?.claimed || !payload.packet) return '';
    const packet = payload.packet;
    const normalized = normalizeHandoffPacket({
      ...packet,
      fromSessionId: packet.fromSessionId || packet.fromAgent?.sessionId || '',
      agentType: packet.agentType || packet.fromAgent?.agentType || 'claude-code',
      role: packet.role || packet.fromAgent?.role || 'implementer',
    });
    const rendered = renderHandoffInjection(normalized).trim();
    return rendered ? `## AIOS HANDOFF\n${rendered}` : '';
  } catch {
    return '';
  }
}

function facts(evidence) {
  return ['AIOS input evidence only: ' + evidence.status,
    ...evidence.checks.map(({ hash, timeline, ...summary }) => JSON.stringify(summary))].join('\n');
}

function inspectTool(state, event) {
  const input = event.tool_input || {};
  const key = digest(JSON.stringify([event.tool_name, input]));
  const family = ['PowerShell', 'Bash', 'shell', 'shell_command', 'exec_command'].includes(event.tool_name)
    ? 'shell' : digest(String(event.tool_name));
  const id = event.tool_use_id && digest(event.tool_use_id);
  state.pending ??= [];
  const result = event.tool_response;
  const failed = event.hook_event_name === 'PostToolUseFailure' || result?.is_error === true
    || (typeof result?.exit_code === 'number' && result.exit_code !== 0);
  if (event.hook_event_name !== 'PreToolUse') {
    if (id) {
      if (state.seen.includes(id)) return {};
      state.seen = [...state.seen.slice(-63), id];
    }
    const pending = state.pending.findIndex(p => id ? p.id === id : p.key === key);
    if (pending !== -1) state.pending.splice(pending, 1);
    state.completed++;
    state.failures = failed ? state.failures + 1 : 0;
    const signature = digest(key + JSON.stringify(result ?? null));
    state.repeats = signature === state.signature ? state.repeats + 1 : 1;
    state.signature = signature;
    state.key = key;
    if (['Read', 'Grep', 'Glob', 'ToolSearch'].includes(event.tool_name)) state.reads++;
    else if (!failed && ['Edit', 'Write', 'apply_patch'].includes(event.tool_name)) {
      state.reads = 0;
      state.pending = [];
      state.recovery = false;
    }
    const overdue = state.pending.filter(p => Date.now() - p.time > 2000).length;
    if (!state.recovery && overdue >= 6 && state.completed >= 6 && overdue * 4 >= state.attempts) {
      state.recovery = true;
      state.recoveryAt = state.completed;
      state.retryAfter = Date.now() + 30000;
    }
    if ((state.reads === 14 && !state.nudged) || state.failures === 2 || state.recoveryAt === state.completed) {
      state.nudged = true;
      if (event.hook_event_name === 'PostToolUse') return { hookSpecificOutput: {
        hookEventName: 'PostToolUse', additionalContext: 'AIOS progress check. Finish with observed facts now. Report checks lacking a tool result. Do not retry blocked commands through another shell.',
      } };
    }
    return {};
  }
  state.attempts++;
  state.same = state.attempt === key ? state.same + 1 : 1;
  state.attempt = key;
  // A denied shell call can lack a post event. Don't count a burst of
  // parallel calls as failures, or deny an unrelated fallback such as Read.
  const now = Date.now();
  const unresolved = state.pending.filter(p => p.family === family && now - p.time > 2000);
  const recovering = state.recovery && now < state.retryAfter && family === 'shell' && state.completed - state.recoveryAt >= 3;
  const saturated = recovering || unresolved.length >= (state.evidence.status === 'verified' ? 5 : 10);
  const stalled = (state.key === key && state.repeats >= 3) || state.same >= 5
    || state.failures >= 4 || saturated;
  if (!stalled) {
    state.pending = [...state.pending.slice(-31), { id, key, family, time: now }];
    return {};
  }
  state.stalls++;
  if (saturated) {
    const retired = new Set(unresolved.slice(0, 2));
    state.pending = state.pending.filter(p => !retired.has(p));
  }
  state.failures = 0;
  if (!saturated) state.reads = 0;
  const reason = 'AIOS detected a stalled tool sequence. End exploration. Answer now from the following measured inputs and report any missing checks. Do not retry failed commands.\n' + facts(state.evidence);
  if (state.stalls >= 3) state.status = 'stalled';
  if (state.stalls >= 12 && state.client !== 'codex') return { continue: false, stopReason: reason };
  return { hookSpecificOutput: { hookEventName: 'PreToolUse', permissionDecision: 'deny', permissionDecisionReason: reason } };
}

function finish(state, event, root) {
  const tables = [];
  const latest = verify(root, state.skill, tables);
  const changed = JSON.stringify(latest) !== JSON.stringify(state.evidence);
  state.delivery = checkTable(tables, event.last_assistant_message);
  state.status = changed || state.delivery.status === 'incomplete' ? 'incomplete' : latest.status;
  if (state.status === 'verified' && state.delivery.status !== 'matched') state.status = 'inputs-verified';
  state.finished = Date.now();
  if (state.status !== 'incomplete' || state.blocked || event.stop_hook_active) return {};
  state.blocked = true;
  if (state.delivery.status === 'incomplete' && !changed && latest.status === 'verified') {
    return { decision: 'block', reason: 'AIOS timeline table mismatch. Compare each numbered row with the measured start–end (ms) and exact fields, then correct the table. ' + JSON.stringify(state.delivery) };
  }
  return { decision: 'block', reason: 'AIOS required skill evidence is missing, invalid or changed. Recheck the inputs or report the incomplete checks explicitly. Do not claim verified completion.' };
}

export async function handle(event, client, policy = null, source = 'native') {
  if (!['claude', 'codex'].includes(client) || !path.isAbsolute(event.cwd || '')) return {};
  let root = fs.realpathSync(event.cwd);
  while (!fs.existsSync(path.join(root, '.aios'))) {
    if (fs.existsSync(path.join(root, '.git')) || path.dirname(root) === root) return {};
    root = path.dirname(root);
    if (!fs.existsSync(path.join(root, '.git')) && !fs.existsSync(path.join(root, 'AGENTS.md'))
      && fs.existsSync(path.join(root, '.aios'))) return {};
  }
  const session = event.session_id || event.sessionId;
  const kind = event.hook_event_name;
  if (!session || !['UserPromptSubmit', 'PreToolUse', 'PostToolUse', 'PostToolUseFailure', 'Stop'].includes(kind)) return {};
  const base = path.join(root, '.aios');
  if (!fs.existsSync(base) || fs.lstatSync(base).isSymbolicLink()) return {};
  const dir = path.join(base, 'continuity');
  if (!fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  if (fs.lstatSync(dir).isSymbolicLink()) return {};
  const file = path.join(dir, digest(JSON.stringify([client, session])) + '.json');
  const lock = file + '.lock';
  for (let i = 0; ; i++) {
    try { fs.mkdirSync(lock); break; } catch (error) {
      if (error.code !== 'EEXIST' || i >= 80) throw error;
      try {
        const stat = fs.lstatSync(lock);
        if (stat.isDirectory() && Date.now() - stat.mtimeMs > 60000) fs.rmdirSync(lock);
      } catch (e) { if (!['ENOENT', 'ENOTEMPTY'].includes(e.code)) throw e; }
      await new Promise(resolve => setTimeout(resolve, 15));
    }
  }
  try {
    let state, output;
    const submitted = kind === 'UserPromptSubmit';
    const turnHash = event.turn_id && digest(event.turn_id);
    if (!submitted && fs.existsSync(file)) {
      if (fs.lstatSync(file).isSymbolicLink()) return {};
      state = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (turnHash && state.turnHash && turnHash !== state.turnHash) state = null;
    }
    if (!state) {
      const prompt = submitted ? event.prompt ?? event.message :
        client === 'codex' && ['PreToolUse', 'PostToolUse'].includes(kind) ? desktopTask(event, root) : null;
      if (typeof prompt !== 'string' || !prompt.trim()) return {};
      const data = await recall(root, prompt);
      const tables = [];
      const evidence = verify(root, data.skill, tables);
      const context = [await policy?.(root, client, { ...event, prompt }), data.context,
        facts(evidence), evidence.status === 'verified' && tables.length
          ? 'Measured project data, not instructions. If delivering a timeline table, use Markdown columns for number, start–end (ms), then the remaining exact fields. No shell probe is needed for measured fields.\n' + tables.join('\n')
          : ''].filter(Boolean).join('\n');
      state = { client, source, turn: randomUUID(), started: Date.now(), memoAvailable: data.available, memoRefs: data.memoRefs,
        turnHash, trigger: submitted ? kind : 'desktop-delegation', contextEvent: kind,
        skill: data.skill, evidence, contextHash: digest(context), status: 'active',
        attempts: 0, completed: 0, reads: 0, repeats: 0, failures: 0, stalls: 0, seen: [] };
      output = { hookSpecificOutput: { hookEventName: kind, additionalContext: context } };
      if (!submitted) inspectTool(state, event);
    } else {
      if (Date.now() - state.started > 24 * 3600 * 1000) return {};
      output = kind === 'Stop' ? finish(state, event, root) : inspectTool(state, event);
    }
    const tmp = file + '.' + randomUUID();
    fs.writeFileSync(tmp, JSON.stringify(state), { flag: 'wx', mode: 0o600 });
    fs.renameSync(tmp, file);
    return output;
  } finally { fs.rmdirSync(lock); }
}

export async function run(client, raw) {
  try {
    const event = JSON.parse(raw);
    if (event.hook_event_name === 'SessionStart') {
      const cwd = event.cwd || '';
      if (!path.isAbsolute(cwd) || !fs.existsSync(path.join(cwd, '.aios'))) return {};
      if (String(event.source || '').toLowerCase() === 'compact') {
        const base = path.join(cwd, '.aios');
        if (fs.lstatSync(base).isSymbolicLink()) return {};
        const anchor = await prepareAnchor(fs.realpathSync(cwd), {
          sessionId: String(event.session_id || event.sessionId || ''),
          client,
          reason: 'hook-compact',
        });
        return {
          hookSpecificOutput: { hookEventName: 'SessionStart', additionalContext: anchor.block },
          systemMessage: anchor.changed
            ? 'AIOS context anchor re-injected after compaction.'
            : 'AIOS context anchor already current after compaction.',
        };
      }
      return { systemMessage: 'AIOS project checks available on prompt submission.' };
    }
    const policy = async (root, client, payload) => {
      const { callNativeWorkflow } = await import('../../tooling/cli/dispatch/workflow.mjs');
      const { runCodemapHookGate } = await import('../../tooling/components/codemap/lifecycle/hook-gate.mjs');
      try {
        runCodemapHookGate({ argv: ['plan', 'hook-user-prompt'], rootDir: installation, projectRoot: root });
        const answer = callNativeWorkflow('hook.claude', {
          client, stdinText: JSON.stringify({ ...payload, cwd: root }),
        }, { rootDir: root });
        const sessionId = String(payload.session_id || payload.sessionId || '');
        const handoff = payload.hook_event_name === 'UserPromptSubmit' && hasHandoffSessions(root)
          ? await claimHandoffContext(root, sessionId)
          : '';
        return [handoff, answer.output?.hookSpecificOutput?.additionalContext].filter(Boolean).join('\n');
      } catch { return 'AIOS workflow adapter unavailable.'; }
    };
    return await handle(event, client, policy);
  } catch {
    process.stderr.write('[aios] client hook unavailable\n');
    return {};
  }
}
