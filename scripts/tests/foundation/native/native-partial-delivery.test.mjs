/* 中文注释：native partial 的“送达门”——行为级，不是 grep 级。
 *
 * 背景（2026-10-30 实测）：`client-sources/native-base/shared/partials/` 里 10 个 partial，
 * 只有 `core/core-instructions.md` 真的被 composeNativeMarkdown 读进模型可见面；
 * 其余 9 个没有任何 loader 引用（`readSharedMarkdownParts` 本身零调用者）。
 * 仓库代码与已安装运行时（~/.rexcil/aios）结论一致。
 *
 * 这道门要防的错误很具体：把“我写了一份细则文件”当成“我把它送达了模型”。
 * 因此判定只用客观事实：真跑投影、真记录 loader 读了哪些文件、真检查产物里有没有该段落标题。
 *
 * disposition 是显式声明的（不是猜的）：
 * - composed            ：必须被真实投影读到，且产物文本里能查到它的 H2 标题；
 * - documentation-only  ：刻意不投递，只作人类参考文档，担保它不与 live 面冲突（见一致性断言）。
 * 新出现的 partial 没有 disposition → 失败；被读到却没有标成 composed → 失败（说明投递面悄悄变了）。
 */
import assert from 'node:assert/strict';
import fs from 'node:fs';
import fsp from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

const PARTIALS_REL_DIR = path.join('client-sources', 'native-base', 'shared', 'partials');

test('continuity binds desktop delegation only to its own project, session and turn', async t => {
  const { handle } = await import('../../../lib/clients/continuity/hook.mjs');
  const cwd = fs.realpathSync(await fsp.mkdtemp(path.join(os.tmpdir(), 'aios-desktop-')));
  const home = process.env.CODEX_HOME;
  process.env.CODEX_HOME = path.join(cwd, 'home');
  t.after(async () => {
    if (home == null) delete process.env.CODEX_HOME;
    else process.env.CODEX_HOME = home;
    await fsp.rm(cwd, { recursive: true, force: true });
  });
  fs.mkdirSync(path.join(cwd, '.aios'));
  const skill = path.join(cwd, 'skills/dialogue');
  fs.mkdirSync(skill, { recursive: true });
  fs.writeFileSync(path.join(skill, 'SKILL.md'), '校对对白实测时间线');
  const session_id = '01020304-0000-7000-8000-000000000000';
  const transcript_path = path.join(process.env.CODEX_HOME, 'sessions', 'rollout-test-' + session_id + '.jsonl');
  fs.mkdirSync(path.dirname(transcript_path), { recursive: true });
  const input = '<codex_delegation>\n  <source_thread_id>' + session_id + '</source_thread_id>\n  <input>校对对白实测时间线</input>\n</codex_delegation>';
  const write = (root, name, namespace = 'codex_app') => fs.writeFileSync(transcript_path, [
    { type: 'session_meta', payload: { id: session_id, cwd: root, originator: 'Codex Desktop' } },
    { type: 'event_msg', payload: { type: 'item_completed', turn_id: 'a', thread_id: session_id,
      item: { type: 'FunctionCallOutput', namespace, name, output: input } } },
  ].map(e => JSON.stringify(e)).join('\n') + '\n');
  const pre = extra => handle({ cwd, transcript_path, session_id, turn_id: 'a', hook_event_name: 'PreToolUse', tool_name: 'Bash', ...extra }, 'codex');
  write(os.tmpdir(), 'create_thread');
  assert.deepEqual(await pre(), {});
  write(cwd, 'create_thread', 'unrelated');
  assert.deepEqual(await pre(), {});
  write(cwd, 'create_thread');
  assert.deepEqual(await pre({ turn_id: 'b' }), {});
  assert.deepEqual(await pre({ session_id: 'foreign' }), {});
  const output = await pre();
  assert.equal(output.hookSpecificOutput.hookEventName, 'PreToolUse');
  assert.match(output.hookSpecificOutput.additionalContext, /skills\/dialogue/);
  assert.deepEqual(await pre(), {});
  assert.deepEqual(await pre({ turn_id: 'b' }), {});
  const dir = path.join(cwd, '.aios/continuity');
  const raw = fs.readFileSync(path.join(dir, fs.readdirSync(dir)[0]), 'utf8');
  assert.equal(JSON.parse(raw).attempts, 2);
  assert.doesNotMatch(raw, /校对对白|codex_delegation/);
});

test('continuity hooks are visible to both clients outside the AIOS ledger', async () => {
  const { renderClaudeNativeOutputs } = await import('../../../lib/clients/native/distribution/emitters/claude.mjs');
  const { renderCodexNativeOutputs } = await import('../../../lib/clients/native/distribution/emitters/codex.mjs');
  for (const render of [renderClaudeNativeOutputs, renderCodexNativeOutputs]) {
    const ops = render({ rootDir: process.cwd() }).operations;
    assert.equal(ops.find(op => op.kind === 'json-merge')?.content.hooks, undefined);
    const hooks = ops.find(op => op.kind === 'json-top-level-merge' && op.content.hooks)?.content.hooks;
    for (const name of ['UserPromptSubmit', 'PreToolUse', 'PostToolUse', 'Stop']) {
      assert.ok(hooks?.[name]?.some(g => g.hooks.some(h => h.command.includes('client-hook'))), name);
    }
  }
});

test('continuity resolves a project alias before ranking without bypassing input checks', async t => {
  const { handle } = await import('../../../lib/clients/continuity/hook.mjs');
  const cwd = fs.realpathSync(await fsp.mkdtemp(path.join(os.tmpdir(), 'aios-alias-')));
  t.after(() => fsp.rm(cwd, { recursive: true, force: true }));
  const put = async (file, text) => {
    await fsp.mkdir(path.dirname(path.join(cwd, file)), { recursive: true });
    await fsp.writeFile(path.join(cwd, file), text);
  };
  const run = (hook_event_name, prompt) => handle({ cwd, session_id: 'alias', hook_event_name, prompt }, 'codex');
  const read = async prompt => (await run('UserPromptSubmit', prompt)).hookSpecificOutput.additionalContext;
  const aliases = '.aios/skill-aliases.json';
  const skill = 'skills/outfit/SKILL.md';
  await put(skill, '一套多拍');
  await put('skills/details/SKILL.md', '只看照片细节');
  await put('.aios/skill-evidence.json', JSON.stringify({ outfit: [{ file: 'guide.md', type: 'file' }] }));
  await put('guide.md', 'original');
  assert.doesNotMatch(await read('一套多拍'), /Local skill reference/);
  await put(aliases, JSON.stringify({ 一套多拍: 'outfit', 一件多拍: 'outfit' }));
  for (const prompt of ['一套多拍', ' 一件多拍。', '一套多拍，只看照片细节']) {
    const context = await read(prompt);
    assert.ok(context.includes('Local skill reference: ' + skill));
    assert.match(context, /AIOS input evidence only: verified/);
  }
  await put('guide.md', 'edited');
  assert.equal((await run('Stop')).decision, 'block');
  for (const prompt of ['不要一套多拍', '一套多拍摄', '「一套多拍」']) {
    assert.doesNotMatch(await read(prompt), /Local skill reference/);
  }
  for (const data of ['{', 'null', '{"一套多拍":"../outfit","只看照片细节":"missing"}']) {
    await put(aliases, data);
    assert.doesNotMatch(await read('一套多拍'), /Local skill reference/);
    assert.match(await read('只看照片细节'), /skills\/details\/SKILL\.md/);
  }
});

test('continuity scopes recall, verifies skill artifacts, bounds stalls and resets on new turns', async t => {
  const { handle } = await import('../../../lib/clients/continuity/hook.mjs');
  const cwd = await fsp.mkdtemp(path.join(os.tmpdir(), 'aios-continuity-'));
  t.after(() => fsp.rm(cwd, { recursive: true, force: true }));
  const put = async (name, data) => {
    const file = path.join(cwd, name);
    await fsp.mkdir(path.dirname(file), { recursive: true });
    await fsp.writeFile(file, data);
  };
  await put('skills/scene/SKILL.md', '---\nname: scene\ndescription: 校对场景实测时间线\n---\n验收场景实测时间线');
  await put('facts.json', '[{"id":1}]');
  await put('.aios/skill-evidence.json', JSON.stringify({ scene: [{ file: 'facts.json', type: 'json', minRows: 1 }] }));
  const { createMemoEvent } = await import('../../../lib/memory/memo/storage/events/events-write.mjs');
  const events = ['场景实测时间线 注意间隔', '场景实测时间线 private-note'].map((text, i) =>
    createMemoEvent({ storage: 'file', space: 'default', text, seq: i + 1, agent: 'other', scope: i ? 'agent_private' : 'project_shared' }));
  await put('.aios/memo/file/events.jsonl', events.map(e => JSON.stringify(e)).join('\n')+'\n');
  const run = (hook_event_name, extra = {}) => handle({ cwd, session_id: '../unsafe', hook_event_name, ...extra }, 'claude');
  const prompt = '请校对场景实测时间线';
  const start = await run('UserPromptSubmit', { prompt });
  assert.match(start.hookSpecificOutput.additionalContext, /注意间隔/);
  assert.match(start.hookSpecificOutput.additionalContext, /验收场景实测时间线/);
  assert.doesNotMatch(JSON.stringify(start), /private-note/);
  const tool = { tool_name: 'Read', tool_input: { file_path: 'facts.json' } };
  for (let i = 0; i < 3; i++) {
    await run('PreToolUse', tool);
    await run('PostToolUse', { ...tool, tool_response: 'unchanged' });
  }
  assert.equal((await run('PreToolUse', tool)).hookSpecificOutput.permissionDecision, 'deny');
  await run('UserPromptSubmit', { prompt });
  t.mock.timers.enable({ apis: ['Date'], now: Date.now() });
  for (let i = 0; i < 6; i++) {
    assert.deepEqual(await run('PreToolUse', { tool_name: 'Bash', tool_input: { command: String(i) } }), {});
  }
  t.mock.timers.tick(2100);
  const denied = await run('PreToolUse', { tool_name: 'PowerShell', tool_input: { command: 'version' } });
  assert.equal(denied.hookSpecificOutput.permissionDecision, 'deny');
  assert.match(denied.hookSpecificOutput.permissionDecisionReason, /"rows":1/);
  assert.deepEqual(await run('PreToolUse', tool), {});
  await run('UserPromptSubmit', { prompt });
  assert.deepEqual(await run('PreToolUse', tool), {});
  await put('facts.json', '[]');
  assert.equal((await run('Stop')).decision, 'block');
  assert.deepEqual(await run('Stop', { stop_hook_active: true }), {});
  const root = path.join(cwd, '.aios/continuity');
  const audit = await fsp.readFile(path.join(root, (await fsp.readdir(root))[0]), 'utf8');
  assert.doesNotMatch(audit, /注意间隔|private-note|unchanged|请校对/);
  assert.equal(JSON.parse(audit).status, 'incomplete');
});

test('continuity bounds missing shell results without locking out independent reads or a new turn', async t => {
  const { handle } = await import('../../../lib/clients/continuity/hook.mjs');
  const cwd = await fsp.mkdtemp(path.join(os.tmpdir(), 'aios-retry-'));
  t.after(() => fsp.rm(cwd, { recursive: true, force: true }));
  fs.mkdirSync(path.join(cwd, '.aios'));
  t.mock.timers.enable({ apis: ['Date'], now: Date.now() });
  const run = (hook_event_name, args) => handle({ cwd, session_id: 'recovery', hook_event_name, ...args }, 'claude');
  const shell = i => ({ tool_name: 'Bash', tool_input: { command: String(i) }, tool_use_id: String(i) });
  await run('UserPromptSubmit', { prompt: 'input' });
  for (let i = 0; i < 6; i++) await run('PreToolUse', shell(i));
  t.mock.timers.tick(2100);
  for (let i = 6; i < 15; i++) {
    assert.deepEqual(await run('PreToolUse', shell(i)), {});
    const response = await run('PostToolUse', { ...shell(i), tool_response: String(i) });
    if (i === 11) assert.ok(response.hookSpecificOutput.additionalContext);
  }
  assert.equal((await run('PreToolUse', shell(15))).hookSpecificOutput.permissionDecision, 'deny');
  assert.deepEqual(await run('PreToolUse', { tool_name: 'Read', tool_input: {} }), {});
  t.mock.timers.tick(31000);
  assert.deepEqual(await run('PreToolUse', shell(16)), {});
  await run('UserPromptSubmit', { prompt: 'next' });
  assert.deepEqual(await run('PreToolUse', shell(15)), {});
});

test('continuity upgrades one legacy hook and uninstalls only unchanged groups', async () => {
  const { applyJsonTopLevelMergeOperation, removeOperation } = await import('../../../lib/clients/native/synchronize/sync/operations.mjs');
  const group = command => ({ hooks: [{ type: 'command', command }] });
  const user = group('custom');
  const legacy = group('node E:/aios/scripts/aios.mjs plan hook-user-prompt --client codex');
  const current = group('node "E:/aios/scripts/aios.mjs" client-hook codex');
  const staleCurrent = group('node C:/Users/Administrator/.rexcil/aios/scripts/aios.mjs plan hook-user-prompt --client codex');
  const content = { hooks: { UserPromptSubmit: [current], Stop: [current] } };
  let value = JSON.stringify({ hooks: { UserPromptSubmit: [user, legacy, staleCurrent] }, permissions: {} });
  const ops = { readTextTarget: async () => value, writeTextTarget: async (_, text) => { value = text; } };
  const args = ['test-hooks.json', content, ops, new Map(), {}];
  await applyJsonTopLevelMergeOperation(...args);
  assert.equal(await applyJsonTopLevelMergeOperation(...args), 'reused');
  assert.deepEqual(JSON.parse(value).hooks.UserPromptSubmit, [user, current]);
  await removeOperation(args[0], 'json-top-level-merge', ops, args[3], content);
  assert.deepEqual(JSON.parse(value), { hooks: { UserPromptSubmit: [user] }, permissions: {} });
});

test('continuity managed checks keep project context on stdin and require a completed turn', async t => {
  const { checkCodex } = await import('../../../lib/clients/continuity/codex-check.mjs');
  const { spawn } = await import('node:child_process');
  const cwd = await fsp.mkdtemp(path.join(os.tmpdir(), 'aios-managed-'));
  t.after(() => fsp.rm(cwd, { recursive: true, force: true }));
  await fsp.mkdir(path.join(cwd, '.aios'));
  const launch = complete => (_, args, options) => {
    assert.deepEqual(args, ['exec', '--json', '--sandbox', 'read-only', '-']);
    const script = `
      const input = require('fs').readFileSync(0, 'utf8');
      if (!input.endsWith('test task') || !input.includes('AIOS project references')) process.exit(1);
      const item = { type: 'command_execution', id: 'run', command: 'local task' };
      for (const event of [
        {type:'thread.started',thread_id:'abc'},
        {type:'item.started',item}, {type:'item.completed',item},
        {type:'item.completed',item:{type:'agent_message',text:'checked'}},
        {type:${JSON.stringify(complete ? 'turn.completed' : 'turn.failed')}},
      ]) console.log(JSON.stringify(event));
    `;
    return spawn(process.execPath, ['-e', script], options);
  };
  const result = await checkCodex(cwd, 'test task', launch(true));
  assert.equal(result.answer, 'checked');
  const dir = path.join(cwd, '.aios/continuity');
  const state = JSON.parse(await fsp.readFile(path.join(dir, (await fsp.readdir(dir))[0])));
  assert.equal(state.source, 'managed');
  assert.equal(state.completed, 1);
  await assert.rejects(checkCodex(cwd, 'test task', launch(false)), /did not complete/);
});

test('continuity validates chat rows at Stop and keeps project boundaries across subdirectories', async t => {
  const { handle } = await import('../../../lib/clients/continuity/hook.mjs');
  const dir = await fsp.mkdtemp(path.join(os.tmpdir(), 'aios-table-'));
  t.after(() => fsp.rm(dir, { recursive: true, force: true }));
  const put = (relative, data) => {
    const file = path.join(dir, relative);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, data);
  };
  put('AGENTS.md', 'project');
  put('skills/dialogue/SKILL.md', '校对对白实测时间线');
  put('.workspace/测试短片/facts.json', '[[15,500,"甲","你好"],[510,870,"乙","再见"]]');
  put('.workspace/测试短片/facts.srt', '1\n00:00:00,015 --> 00:00:00,500\n你好\n\n2\n00:00:00,510 --> 00:00:00,870\n再见\n');
  put('.aios/skill-evidence.json', JSON.stringify({ dialogue: [
    { type: 'json', file: '.workspace/{asset}/facts.json', columns: [0, 1, 3], tableColumns: [0, 1, 2, 3] },
    { type: 'srt', file: '.workspace/{asset}/facts.srt', columns: [0, 1, 2] },
  ] }));
  const cwd = path.join(dir, '.workspace/测试短片');
  const call = (hook_event_name, extra) => handle({ session_id: 'sample', cwd, hook_event_name, ...extra }, 'codex');
  const request = { prompt: '《测试短片》校对对白实测时间线' };
  const start = await call('UserPromptSubmit', request);
  assert.match(start.hookSpecificOutput.additionalContext, /你好/);
  const first = '| 01 | 15–500 | 甲 | 你好 |';
  assert.equal((await call('Stop', { last_assistant_message: first })).decision, 'block');
  const last_assistant_message = first + '\n| 2 | 0.510–0.870 | 乙 | 再见 |';
  assert.deepEqual(await call('Stop', { last_assistant_message, stop_hook_active: true }), {});
  const audit = path.join(dir, '.aios/continuity');
  const raw = fs.readFileSync(path.join(audit, fs.readdirSync(audit)[0]), 'utf8');
  assert.equal(JSON.parse(raw).delivery.matched, 2);
  assert.doesNotMatch(raw, /你好|再见/);
  put('.workspace/测试短片/facts.json', '[[15,499,"甲","你好"],[510,870,"乙","再见"]]');
  assert.match((await call('UserPromptSubmit', request)).hookSpecificOutput.additionalContext, /incomplete/);
  fs.mkdirSync(path.join(cwd, '.git'));
  assert.deepEqual(await call('UserPromptSubmit', request), {});
});

// 唯一 owner：哪些 partial 走“送达”，哪些走“人类文档”，新增必须在这里表态。
const PARTIAL_DISPOSITIONS = Object.freeze({
  'core/core-instructions.md': 'composed',
  'core/contextdb.md': 'documentation-only: context 拉取制，投影不注入会话历史；见 AGENTS.md 的 pull-based context 约定',
  'core/codemap.md': 'documentation-only: codemap 工具面由 aios-codemap-ops skill 与 AGENTS.md 的 bounded checkpoint 段承载',
  'core/harness.md': 'documentation-only: long-running harness 走 aios-harness skill 按需加载',
  'clients/agent-routing.md': 'documentation-only: subagent 分派细则的 live 面是角色卡契约 + Dispatch Brief，见下方一致性断言',
  'clients/browser-mcp.md': 'documentation-only: 浏览器约束走 skill-constraints；此 partial 的唯一引用函数无调用者',
  'clients/client-capabilities.md': 'documentation-only: 能力门事实来自 config/host-capabilities.json + aios status，不靠散文复述',
  'clients/team-provider.md': 'documentation-only: team provider 由 rex Command 选择，不由投影文字决定',
  'ops/model-router.md': 'documentation-only: 模型路由由 model-router skill 按需加载',
  'ops/token-discipline.md': 'documentation-only: 压缩面由 RTK/Caveman + aios init 承担，见 AGENTS.md Token Optimization 段',
});

async function listPartials(rootDir) {
  const base = path.join(rootDir, PARTIALS_REL_DIR);
  const out = [];
  const walk = async (dir) => {
    for (const entry of await fsp.readdir(dir, { withFileTypes: true })) {
      const p = path.join(dir, entry.name);
      if (entry.isDirectory()) { await walk(p); continue; }
      if (!entry.name.endsWith('.md')) continue;
      out.push(path.relative(base, p).split(path.sep).join('/'));
    }
  };
  await walk(base);
  return out.sort();
}

function firstHeading(text) {
  return text.split('\n').map((line) => line.trim()).find((line) => line.startsWith('## ')) || '';
}

test('every shared native partial has an explicit delivery disposition', async () => {
  const partials = await listPartials(process.cwd());
  assert.ok(partials.length > 0, 'partials inventory must not be empty');
  const unknown = partials.filter((rel) => !Object.hasOwn(PARTIAL_DISPOSITIONS, rel));
  assert.deepEqual(unknown, [], `new partial without disposition (declare composed or documentation-only): ${unknown.join(', ')}`);
  const stale = Object.keys(PARTIAL_DISPOSITIONS).filter((rel) => !partials.includes(rel));
  assert.deepEqual(stale, [], `disposition names a partial that no longer exists: ${stale.join(', ')}`);
});

test('the delivery gate runs the real projection and trusts behavior over grep', async () => {
  const { composeNativeMarkdown } = await import('../../../lib/clients/native/distribution/emitters/compose.mjs');
  const { ALL_CLIENTS, getClientInstructionFileName } = await import('../../../lib/foundation/clients/registry.mjs');

  const partialsDir = path.join(process.cwd(), PARTIALS_REL_DIR);
  const readFiles = new Set();
  const realReadFileSync = fs.readFileSync;
  fs.readFileSync = function patched(target, ...rest) {
    const value = realReadFileSync.call(fs, target, ...rest);
    try {
      const abs = path.resolve(String(typeof target === 'object' && target?.path ? target.path : target));
      if (abs.startsWith(partialsDir)) readFiles.add(path.relative(partialsDir, abs).split(path.sep).join('/'));
    } catch {
      // 观测不得影响被观测的投影
    }
    return value;
  };

  const clients = ALL_CLIENTS.filter((id) => typeof id === 'string' && getClientInstructionFileName(id));
  const emitted = new Map();
  try {
    for (const client of clients) {
      if (!getClientInstructionFileName(client)) continue;
      emitted.set(client, composeNativeMarkdown({ rootDir: process.cwd(), client }));
    }
  } finally {
    fs.readFileSync = realReadFileSync;
  }

  assert.ok(emitted.size >= 6, `projection must run for the registered clients, got ${emitted.size}`);
  for (const [client, markdown] of emitted) {
    for (const entry of ['AGENTS.md', 'skills/<name>/SKILL.md', 'declare intent yourself',
      'aios_plan_auto_gate', 'aios plan auto-gate --task', '--explicit-intent',
      'memory_recall', 'memo search', 'memory_write', 'memory_checkpoint', 'verification-loop']) {
      assert.ok(markdown.includes(entry), `Missing project continuity guidance in ${client}: ${entry}`);
    }
  }
  for (const [rel, disposition] of Object.entries(PARTIAL_DISPOSITIONS)) {
    const wasRead = readFiles.has(rel);
    if (disposition === 'composed') {
      assert.ok(wasRead, `${rel} is declared composed but no loader read it during real projection`);
      const marker = firstHeading(realReadFileSync.call(fs, path.join(partialsDir, rel), 'utf8'));
      assert.ok(marker, `${rel} has no H2 heading to verify delivery against`);
      const landed = [...emitted.values()].filter((text) => text.includes(marker));
      assert.ok(landed.length > 0, `${rel} was read but its heading never reached any emitted instruction`);
      continue;
    }
    // documentation-only：它就不该被投递。若哪天被投递了，说明有人改了投递面而没改这份声明。
    assert.ok(!wasRead, `${rel} is dispositioned documentation-only but a loader read it — update the disposition`);
  }
});

test('documentation-only routing text must not contradict the surfaces that actually deliver rules', async () => {
  // 中文注释：agent-routing.md 到不了 dispatcher。真正生效的是两处 AIOS 拥有的文字：
  // 角色卡里的 worker 契约、和 Dispatch Brief 的隔离边界。文档必须与它们一致，否则就是误导。
  const { SUBAGENT_CONTEXT_CONTRACT_LINES } = await import('../../../lib/foundation/agents/emitters/shared.mjs');
  const { renderDispatchBriefMarkdown } = await import('../../../lib/foundation/agents/brief/render.mjs');
  const partialPath = path.join(process.cwd(), PARTIALS_REL_DIR, 'clients', 'agent-routing.md');
  const partial = await fsp.readFile(partialPath, 'utf8');

  const briefText = renderDispatchBriefMarkdown({
    schemaVersion: 1,
    objective: 'pin the delivery gate',
    outputSchema: 'scripts/lib/tooling/specs/registry/dispatch-brief.schema.v1.json',
    ownedPathPrefixes: ['scripts/lib/'],
    acceptance: ['gate runs'],
    upstreamRefs: [],
    forbidden: ['editing files outside owned paths'],
  });

  const isolationLines = [...SUBAGENT_CONTEXT_CONTRACT_LINES, briefText]
    .join('\n')
    .toLowerCase();

  assert.match(partial, /self-contained brief/u, 'routing doc must keep requiring a self-contained brief');
  assert.match(briefText, /do not rely on inheriting the parent conversation/iu, 'the brief must not depend on inherited context');
  assert.match(briefText, /return `blocked` naming the missing item/iu, 'missing facts must resolve to blocked, not guessing');
  // 文档里承诺的三件事，live 面必须逐条真的说到（卡片与 Brief 合并后的文字里）。
  const promises = [
    ['no inherited-context dependency', /do not rely on inheriting the parent conversation/iu],
    ['blocked on missing fact', /\breturn\b[^\n]*\bblocked\b/iu],
    ['no transcript asking', /paste its transcript/iu],
  ];
  for (const [label, pattern] of promises) {
    assert.match(isolationLines, pattern, `live surfaces never state: ${label}`);
  }
});
