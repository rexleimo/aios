import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { isDeepStrictEqual, parseArgs } from 'node:util';
import { codexHomeDir } from '../../clients/native/distribution/emitters/codex-config.mjs';
import { inspectCodexClient } from '../../clients/native/health/delivery-probe.mjs';
import { readTomlEntries } from '../../clients/mcp/formats/toml-editor.mjs';
import { hasMarker } from '../aios-init/agent-config.mjs';
import { stop } from '../aios-init/codex-delivery.mjs';

function registration(rootDir, env, others) {
  try {
    const raw = fs.readFileSync(path.join(codexHomeDir(env), 'config.toml'), 'utf8');
    const { entries } = readTomlEntries(raw, ['mcp_servers']);
    const server = entries['aios-workflow'];
    others.push(...Object.keys(entries).filter(name => name !== 'aios-workflow'));
    if (!server) return 'missing';
    if (server.enabled === false) return 'disabled';
    const script = path.join(rootDir, 'scripts', 'aios-mcp-server.mjs');
    if (server.command !== process.execPath || !isDeepStrictEqual(server.args, [script, '--workflow-only'])
      || server.cwd || !fs.existsSync(script)) return 'different-runtime';
    return 'configured';
  } catch (error) {
    return error.code === 'ENOENT' ? 'missing' : 'unreadable';
  }
}

function hookStatus(root, hooks) {
  const file = path.join(root, '.codex', 'hooks.json');
  let groups;
  try { groups = JSON.parse(fs.readFileSync(file, 'utf8'))?.hooks?.Stop; }
  catch (error) { return error.code === 'ENOENT' ? 'missing' : 'invalid'; }
  if (!Array.isArray(groups)) return 'missing';
  const keys = new Set();
  for (const [i, group] of groups.entries()) {
    if (!Array.isArray(group?.hooks) || group.matcher) continue;
    for (const [j, hook] of group.hooks.entries()) {
      if (isDeepStrictEqual(hook, stop)) keys.add(file + ':stop:' + i + ':' + j);
    }
  }
  if (!keys.size) return 'missing-or-modified';
  if (!hooks) return 'unknown';
  const hook = hooks.find(h => keys.has(h.key) && h.eventName === 'stop' && h.source === 'project'
    && h.handlerType === 'mcpTool' && h.server === stop.server && h.tool === stop.tool);
  if (!hook) return 'not-loaded';
  if (!hook.enabled) return 'disabled';
  return hook.trustStatus === 'trusted' ? 'trusted' : 'untrusted';
}

export function continuityStatus(root, rootDir, hooks) {
  const file = path.join(root, '.codex', 'hooks.json');
  let declared;
  try { declared = JSON.parse(fs.readFileSync(file, 'utf8')).hooks; }
  catch { return 'absent'; }
  if (!JSON.stringify(declared || {}).includes('client-hook codex')) return 'absent';
  const command = 'node "' + rootDir.replaceAll('\\', '/') + '/scripts/aios.mjs" client-hook codex';
  const events = ['userPromptSubmit', 'preToolUse', 'postToolUse', 'stop'];
  for (const event of events) {
    const name = event[0].toUpperCase() + event.slice(1);
    const groups = declared[name];
    if (!Array.isArray(groups) || !groups.some(g => !g?.matcher && Array.isArray(g?.hooks)
      && g.hooks.some(h => h?.type === 'command' && h.command === command))) return 'missing-or-modified';
    if (!hooks) return 'unknown';
    const loaded = hooks.find(h => h.eventName === event && h.source === 'project'
      && h.sourcePath === file && h.command === command && !h.matcher);
    if (!loaded) return 'not-loaded';
    if (!loaded.enabled) return 'disabled';
    if (loaded.trustStatus !== 'trusted') return 'untrusted';
  }
  return 'trusted';
}

export async function codexDeliveryCheck({ projectRoot, rootDir, env = process.env, client = 'all', probe = inspectCodexClient }) {
  if (!['all', 'codex'].includes(client)) return null;
  if (!hasMarker(projectRoot, 'AGENTS.md') && client !== 'codex') return null;
  const root = fs.realpathSync.native(projectRoot);
  const git = !fs.existsSync(path.join(root, '.git')) ? 'not-root'
    : spawnSync('git', ['rev-parse', '--show-object-format'], {
      cwd: root, env, timeout: 3000, windowsHide: true, stdio: 'ignore',
    }).status === 0 ? 'ready' : 'inaccessible';
  const others = [];
  const setup = registration(rootDir, env, others);
  const live = setup === 'configured' ? await probe(root, env, others).catch(() => null) : null;
  const review = live?.review || (setup === 'configured' ? 'unknown' : setup);
  const hook = hookStatus(root, live?.hooks);
  const continuity = continuityStatus(root, rootDir, live?.hooks);
  const fixes = [];
  if (!['trusted', 'absent'].includes(continuity)) fixes.push('Review all four AIOS client-hook commands under Project in Codex /hooks. Check the installation path before trusting.');
  if (git !== 'ready') fixes.push('Run git status at the repository root and check Git ownership, permissions and PATH.');
  if (!hasMarker(root, 'AGENTS.md') || setup === 'missing' || hook === 'missing') fixes.push('Run aios init --agent codex at the Git root.');
  if (review !== 'available') fixes.push('Check the aios-workflow server and aios_delivery in Codex /mcp.');
  if (hook === 'not-loaded') fixes.push('Check project trust and enable Codex hooks.');
  if (hook !== 'trusted') fixes.push('Inspect the project Stop hook with /hooks and trust only the verified definition.');
  const ready = !fixes.length;
  const detail = ['Git=' + git, 'review=' + review, 'Stop=' + hook, 'continuity=' + continuity,
    'fallback=' + (ready ? 'ready' : 'not-confirmed'), 'exec-approval=unverified'];
  if (live?.problem) detail.push('probe=' + live.problem);
  fixes.push('Non-interactive Codex requires tool approval. Verify your approval policy before automation.');
  return { id: 'doctor:codex-delivery', item: 'Codex delivery', status: ready ? 'ok' : 'warn',
    note: detail.join(' '), fix: fixes.join(' ') };
}

// 原生 doctor 保留自己的报告、JSON 和严格模式。CLI 仅传递同一份实测结果。
export async function nativeDeliveryCheck(argv, context) {
  const { values } = parseArgs({ args: argv.slice(1), strict: false, allowPositionals: true,
    options: { 'project-root': { type: 'string' }, client: { type: 'string' } } });
  if (values.help || values.h || values.native) return null;
  const projectRoot = path.resolve(values['project-root'] || context.projectRoot || process.cwd());
  if (!fs.existsSync(projectRoot)) return null;
  const check = await codexDeliveryCheck({ ...context, projectRoot, client: values.client || 'all' });
  return check && JSON.stringify({ projectRoot, check });
}
