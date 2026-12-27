/* 中文注释：codex 用户级 config.toml 同步（trust + MCP）行为测试。 */
import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtemp } from 'node:fs/promises';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';

import {
  buildManagedCodexConfig,
  codexHomeDir,
  stripManagedTables,
  syncCodexHomeConfig,
} from '../../../lib/clients/native/distribution/emitters/codex-config.mjs';
import { installSelectorArtifact, temporaryRoot } from '../platform/native/compat/auth/fixtures/artifact.mjs';
import { readTomlEntries } from '../../../lib/clients/mcp/formats/toml-editor.mjs';

const ROOT = mkdtempSync(path.join(temporaryRoot(), 'aios-codex-auth-precondition-'));
installSelectorArtifact(ROOT);
after(() => rmSync(ROOT, { recursive: true, force: true }));

function memoryFs(initialFiles = {}) {
  const files = new Map(Object.entries(initialFiles));
  const impl = {
    readFile: async (p) => {
      if (!files.has(p)) { const e = new Error('no'); e.code = 'ENOENT'; throw e; }
      return files.get(p);
    },
    writeFile: async (p, data) => { files.set(p, data); },
    rename: async (from, to) => { files.set(to, files.get(from)); files.delete(from); },
    mkdir: async () => {},
  };
  return { impl, files };
}

function configPath(home) {
  return path.join(codexHomeDir({}, home), 'config.toml');
}

test('buildManagedCodexConfig: trust 段 + 五大 MCP 表 + 管理区标记', () => {
  const config = buildManagedCodexConfig({ rootDir: ROOT });
  const projectHeader = `[projects.'${ROOT}']`;
  assert.match(config, new RegExp(projectHeader.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')));
  assert.match(config, /trust_level = "trusted"/);
  for (const name of ['code-review-graph', 'mcp-browser-use', 'aios-auth-tools', 'aios-shell', 'aios-memory']) {
    assert.match(config, new RegExp(`\\[mcp_servers\\.${name}\\]`));
  }
  const shellSection = config.slice(config.indexOf('[mcp_servers.aios-shell]'), config.indexOf('[mcp_servers.aios-memory]'));
  assert.match(shellSection, /args = \["shell"\]/u, 'native aios-shell wires directly to aios-native shell');
  assert.doesNotMatch(shellSection, /AIOS_MCP_PROXY/u, 'native aios-shell does not wrap deprecated proxy');
  assert.match(config, /# >>> aios-managed-begin/);
  assert.match(config, /# <<< aios-managed-end/);
});

/* 中文注释：安装树里的 CWD 是升级杀手——Windows 上目录改名只被“某进程 CWD 在该子树内”拦住
 * （实测：文件句柄/watch 句柄/Chrome profile 句柄都不拦），而 `aios update` 换入正是把旧安装目录
 * 改名让位。用户级配置不能把任一项目的工作区固定成安装目录。 */
test('buildManagedCodexConfig: 项目服务使用 Codex 当前工作区', () => {
  const config = buildManagedCodexConfig({ rootDir: ROOT });
  const { entries } = readTomlEntries(config, ['mcp_servers']);
  for (const name of ['mcp-browser-use', 'aios-memory', 'aios-shell', 'aios-auth-tools', 'code-review-graph']) {
    assert.ok(entries[name], `Missing registration for ${name}`);
    assert.equal(entries[name].cwd, undefined, `${name} must inherit the project cwd`);
  }
  assert.equal(entries['aios-memory'].env?.AIOS_WORKSPACE_ROOT, undefined);
});

test('one Codex registration keeps two projects’ writes, pins and searches separate', () => {
  // Run the real Node fallback from a temporary install, including its generated args.
  const entry = new URL('../../../memory-mcp-server.mjs', import.meta.url);
  mkdirSync(path.join(ROOT, 'scripts'), { recursive: true });
  writeFileSync(path.join(ROOT, 'scripts/memory-mcp-server.mjs'), `import ${JSON.stringify(entry.href)};`);
  const config = buildManagedCodexConfig({ rootDir: ROOT });
  const server = readTomlEntries(config, ['mcp_servers']).entries['aios-memory'];
  const env = { ...process.env, AIOS_HOME: ROOT, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1' };
  delete env.AIOS_WORKSPACE_ROOT;
  function call(project, name, args) {
    const cwd = path.join(ROOT, project);
    mkdirSync(path.join(cwd, '.aios'), { recursive: true });
    const request = { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } };
    const result = spawnSync(server.command, server.args, {
      cwd: server.cwd ?? cwd, env: { ...env, ...server.env }, windowsHide: true,
      input: JSON.stringify(request) + '\n', encoding: 'utf8', timeout: 15_000,
    });
    assert.equal(result.status, 0, result.error?.message || result.stderr);
    const { result: reply } = JSON.parse(result.stdout);
    assert.ok(!reply.isError, reply.content[0].text);
    return reply.content[0].text;
  }
  call('videos', 'memory_write', { text: 'draftneedle 合并草稿' });
  call('videos', 'memory_checkpoint', { text: 'scriptneedle 先审文案' });
  for (const query of ['draftneedle', 'scriptneedle']) {
    assert.ok(call('videos', 'memory_recall', { query }).includes(query));
    assert.equal(call('other', 'memory_recall', { query }), 'No memory hits for this query.');
  }
});

test('syncCodexHomeConfig: 旧版安装目录绑定在重新同步后解除', async () => {
  const home = path.join(ROOT, 'legacy-home');
  const target = configPath(home);
  const old = [
    '# >>> aios-managed-begin (AIOS codex trust + MCP; do not edit inside) >>>',
    '[mcp_servers.aios-memory]',
    'command = "node"',
    '[mcp_servers.aios-memory.env]',
    `AIOS_WORKSPACE_ROOT = '${ROOT}'`,
    '# <<< aios-managed-end <<<',
  ].join('\n');
  const { impl, files } = memoryFs({ [target]: `[mcp_servers.personal]\ncommand = "keep"\n${old}` });
  const options = { rootDir: ROOT, env: {}, homeDir: home, fsImpl: impl };
  assert.equal((await syncCodexHomeConfig(options)).status, 'updated');
  assert.match(files.get(target), /\[mcp_servers\.aios-memory\]/u);
  assert.doesNotMatch(files.get(target), /AIOS_WORKSPACE_ROOT/u);
  assert.match(files.get(target), /command = "keep"/u);
  assert.equal((await syncCodexHomeConfig(options)).status, 'reused');
});

test('syncCodexHomeConfig: 空目录 → created 且只含一个管理区', async () => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'aios-codex-home-'));
  const { impl, files } = memoryFs();
  const result = await syncCodexHomeConfig({ rootDir: ROOT, homeDir: home, fsImpl: impl });
  assert.equal(result.status, 'created');
  const raw = files.get(configPath(home));
  assert.ok(raw);
  assert.equal(raw.match(/# >>> aios-managed-begin/gu)?.length, 1);
  assert.match(raw, /trust_level = "trusted"/);
});

test('syncCodexHomeConfig: 幂等重入 → reused', async () => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'aios-codex-home-'));
  const { impl } = memoryFs();
  await syncCodexHomeConfig({ rootDir: ROOT, homeDir: home, fsImpl: impl });
  const result = await syncCodexHomeConfig({ rootDir: ROOT, homeDir: home, fsImpl: impl });
  assert.equal(result.status, 'reused');
});

test('syncCodexHomeConfig: 保留用户自有内容，剥离无标记的历史 AIOS 段', async () => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'aios-codex-home-'));
  const legacy = [
    '[model]',
    'name = "gpt-5.6-sol"',
    '',
    '[mcp_servers.aios-memory]',
    'command = "node"',
    '',
    `[projects.'${ROOT}']`,
    'trust_level = "trusted"',
  ].join('\n');
  const { impl, files } = memoryFs({ [configPath(home)]: legacy });
  const result = await syncCodexHomeConfig({ rootDir: ROOT, homeDir: home, fsImpl: impl });
  assert.equal(result.status, 'updated');
  const raw = files.get(configPath(home));
  assert.match(raw, /\[model\]/);
  assert.match(raw, /name = "gpt-5\.6-sol"/);
  assert.equal(raw.match(/\[mcp_servers\.aios-memory\]/gu)?.length, 1);
  assert.equal(raw.match(new RegExp(`\\[projects\\.'${ROOT.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')}'\\]`, 'gu'))?.length, 1);
});

test('syncCodexHomeConfig: 保留已有的钩子审核记录，不因项目信任添加新授权', async () => {
  const home = path.join(ROOT, 'hook-home');
  const key = path.join(ROOT, '.codex', 'hooks.json') + ':stop:0:0';
  const approval = `[hooks.state.${JSON.stringify(key)}]\ntrusted_hash = "sha256:${'a'.repeat(64)}"\n`;
  const previous = `[projects.'${ROOT}']\ntrust_level = "trusted"\n${approval}`;
  const file = path.join(home, 'config.toml');
  const { impl, files } = memoryFs({ [file]: previous });
  const options = { rootDir: ROOT, env: { CODEX_HOME: home }, fsImpl: impl };
  assert.equal((await syncCodexHomeConfig(options)).status, 'updated');
  assert.equal((await syncCodexHomeConfig(options)).status, 'reused');
  assert.equal(stripManagedTables(files.get(file), { rootDir: ROOT }), approval.trimEnd());
  assert.equal(files.get(file).match(/trusted_hash/gu)?.length, 1);
});

test('stripManagedTables: 管理区整体移除，区外内容保留', () => {
  const raw = [
    'keep_me = true',
    '# >>> aios-managed-begin (AIOS codex trust + MCP; do not edit inside) >>>',
    '[mcp_servers.aios-memory]',
    'command = "node"',
    '# <<< aios-managed-end <<<',
    '[other]',
    'value = 1',
  ].join('\n');
  const next = stripManagedTables(raw, { rootDir: ROOT });
  assert.match(next, /keep_me = true/);
  assert.match(next, /\[other\]/);
  assert.doesNotMatch(next, /aios-memory/);
});

test('syncCodexHomeConfig: 易失 rootDir 不得写持久 config.toml（B7 同源守卫）', async () => {
  const volatileRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-bsk-switch-VOLATILE-'));
  const { impl, files } = memoryFs();
  const persistentHome = '/persistent/home';
  const result = await syncCodexHomeConfig({ rootDir: volatileRoot, homeDir: persistentHome, fsImpl: impl });
  assert.equal(result.status, 'skipped');
  assert.equal(result.reason, 'volatile-root');
  assert.equal(result.path, path.join(persistentHome, '.codex', 'config.toml'));
  assert.equal(files.size, 0, '一个字节都不能写');
});

test('syncCodexHomeConfig: 沙箱到沙箱（两边都易失）照旧放行', async () => {
  const volatileRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-bsk-switch-SANDBOX-'));
  installSelectorArtifact(volatileRoot);
  const sandboxHome = await mkdtemp(path.join(os.tmpdir(), 'aios-codex-sandbox-'));
  const { impl, files } = memoryFs();
  const result = await syncCodexHomeConfig({ rootDir: volatileRoot, homeDir: sandboxHome, fsImpl: impl });
  assert.equal(result.status, 'created');
  const written = files.get(path.join(sandboxHome, '.codex', 'config.toml'));
  assert.ok(written && written.includes(volatileRoot), '沙箱内写沙箱路径是预期行为');
});

test('stripManagedTables: 解码键后剥离，不让同一路径以两种拼写并存', () => {
  const winRoot = path.resolve('C:/Users/Administrator/.rexcil/aios');
  // 真实 codex 写法：basic string 里反斜杠要转义，所以文件字节是两个反斜杠。
  const escapedRoot = String.raw`"C:\\Users\\Administrator\\.rexcil\\aios"`;
  const escapedOther = String.raw`"c:\\users\\administrator\\other"`;
  const raw = [
    'model = "gpt-5"',
    '',
    `# codex 自己写的：[projects.${escapedRoot}]`,
    'trust_level = "trusted"',
    '',
    '# 无关项目必须保留（不是同一个解码后的键）',
    `[projects.${escapedOther}]`,
    'trust_level = "trusted"',
    '',
    '# 字面量式同一路径也要剥离',
    `[projects.'${winRoot}']`,
    'trust_level = "trusted"',
    '',
    '# 解不开的键（非法转义）一律保留：宁可不剔，不能猜着删别人的数据',
    String.raw`[projects."bad\escape"]`,
    'trust_level = "trusted"',
    '',
    '[mcp_servers.user-owned]',
    'command = "keep-me"',
  ].join('\n');

  const stripped = stripManagedTables(raw, { rootDir: winRoot });

  const projectHeaders = stripped.split('\n').filter((line) => /^\[projects\./.test(line));
  assert.deepEqual(projectHeaders, [
    `[projects.${escapedOther}]`,
    String.raw`[projects."bad\escape"]`,
  ]);
  assert.equal(
    projectHeaders.some((line) => line.includes('rexcil')),
    false,
    'AIOS root 的两种拼写都得被剔掉'
  );
  assert.match(stripped, /command = "keep-me"/);
  assert.match(stripped, /model = "gpt-5"/);
});

test('syncCodexHomeConfig: 用户文件已有转义形式的同键表时不产生重复键', async () => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'aios-codex-dup-'));
  const root = path.join(ROOT, 'rexcil', 'aios\\fixture');
  mkdirSync(root, { recursive: true });
  installSelectorArtifact(root);
  const target = configPath(home);
  const { impl, files } = memoryFs({
    [target]: [
      'model = "gpt-5"',
      '',
      `[projects.${JSON.stringify(root)}]`,
      'trust_level = "trusted"',
      '',
    ].join('\n'),
  });

  await syncCodexHomeConfig({ rootDir: root, env: { CODEX_HOME: home }, fsImpl: impl });
  const text = files.get(target);

  const headers = text.split('\n').filter((line) => /^\[projects\./.test(line));
  assert.equal(headers.length, 1, `trust 表只能有一份，实际：${JSON.stringify(headers)}`);
  assert.match(headers[0], /rexcil/, '留下的必须是 AIOS root 那一份');
  assert.match(text, /model = "gpt-5"/, '用户自有内容不动');
});

test('stripManagedTables: 无标记遗留表只吞到自己的表头边界，人类后续表必须保留', () => {
  const root = path.resolve('C:/Users/Someone/.rexcil/aios');
  const raw = [
    'model = "gpt-5"',
    '',
    `[projects.'${root}']`,
    'trust_level = "trusted"',
    '',
    '# 下一个表头就是边界：以下是人类自己的表',
    '[mcp_servers.personal]',
    'command = "keep-me"',
    '',
    '[features]',
    'hooks = true',
  ].join('\n');

  const stripped = stripManagedTables(raw, { rootDir: root });
  assert.match(stripped, /model = "gpt-5"/);
  assert.match(stripped, /command = "keep-me"/);
  assert.match(stripped, /hooks = true/);
  assert.equal(stripped.includes('trust_level'), false, 'AIOS 拥有的那一段要被剔掉');
});

test('buildManagedCodexConfig: 原生 browser 二进制存在时 mcp-browser-use 直连 aios-native browser', () => {
  const nativeRoot = mkdtempSync(path.join(temporaryRoot(), 'aios-codex-browser-native-'));
  try {
    const artifact = installSelectorArtifact(nativeRoot, { services: ['auth', 'browser', 'shell'], commands: ['cred'] });
    const config = buildManagedCodexConfig({ rootDir: nativeRoot });
    const section = config.slice(config.indexOf('[mcp_servers.mcp-browser-use]'), config.indexOf('[mcp_servers.aios-auth-tools]'));
    assert.ok(section.includes(`command = ${JSON.stringify(artifact.binary)}`));
    assert.match(section, /args = \["browser"\]/u);
    assert.doesNotMatch(section, /^\s*cwd\s*=/mu);
  } finally {
    rmSync(nativeRoot, { recursive: true, force: true });
  }
});

test('syncCodexHomeConfig(workflowOnly): CRLF 注释配置重复同步仍幂等且不改用户字节', async () => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'aios-codex-crlf-'));
  const original = [
    '# user comment keep',
    'model = "gpt-5"',
    '',
    '[mcp_servers.personal]',
    'command = "keep-me"',
    '',
  ].join('\r\n');
  const target = configPath(home);
  const { impl, files } = memoryFs({ [target]: original });

  const first = await syncCodexHomeConfig({ rootDir: ROOT, homeDir: home, fsImpl: impl, workflowOnly: true });
  assert.equal(first.status, 'updated');
  const afterFirst = files.get(target);
  assert.ok(afterFirst.startsWith(original), '用户字节前缀必须原样保留');
  assert.match(afterFirst, /# user comment keep\r\nmodel = "gpt-5"\r\n/u);
  assert.match(afterFirst, /\[mcp_servers\.personal\]\r\ncommand = "keep-me"\r\n/u);
  const managedCount = afterFirst.split('[mcp_servers.aios-workflow]').length - 1;
  assert.equal(managedCount, 1, '只能写一个托管 workflow 表');

  const second = await syncCodexHomeConfig({ rootDir: ROOT, homeDir: home, fsImpl: impl, workflowOnly: true });
  assert.equal(second.status, 'reused');
  assert.equal(files.get(target), afterFirst, '第二次同步必须逐字节不变');
});

test('buildManagedCodexConfig: browser CDP URL follows canonical profile config', () => {
  const root = mkdtempSync(path.join(temporaryRoot(), 'aios-codex-cdp-config-'));
  installSelectorArtifact(root);
  try {
    mkdirSync(path.join(root, 'config'), { recursive: true });
    writeFileSync(path.join(root, 'config', 'browser-profiles.json'), JSON.stringify({
      profiles: { default: { cdpPort: 9444 } },
    }));
    const config = buildManagedCodexConfig({ rootDir: root });
    assert.ok(config.includes('BROWSER_USE_CDP_URL = \"http://127.0.0.1:9444\"'));
    assert.ok(!config.includes('BROWSER_USE_CDP_URL = \"http://127.0.0.1:9222\"'));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
