import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { buildAiosMcpProxyServer, buildAiosShellMcpServer, isAiosMcpProxyEntry, unwrapAiosMcpProxyEntry } from '../../../lib/foundation/interception/transport/mcp/proxy/proxy-config.mjs';
import { inspectMcpProxyTarget } from '../../../lib/foundation/interception/transport/mcp/proxy/proxy-inspector.mjs';
import { buildShellMcpServer } from '../../../lib/tooling/components/browser/mcp/mcp-server-builders.mjs';
import { buildManagedCodexConfig } from '../../../lib/clients/native/distribution/emitters/codex-config.mjs';
import { migrateOneMcpOpencodeJson } from '../../../lib/tooling/components/browser/mcp/formats/mcp-opencode.mjs';
import { migrateOneMcpToml } from '../../../lib/tooling/components/browser/mcp/formats/mcp-toml.mjs';
import { resolveMemoryRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';
import { buildAiosPiMcpServers } from '../../../lib/tooling/components/integrations/pi/mcp-adapter.mjs';
import { authenticateArtifact } from './native/compat/auth/fixtures/artifact.mjs';

test('shell configuration selects the installed Go runtime behind the existing compression proxy', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-config-'));
  try {
    const binary = path.join(rootDir, 'dist', 'native', process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    mkdirSync(path.dirname(binary), { recursive: true });
    writeFileSync(binary, '', { mode: 0o755 });
    authenticateArtifact(rootDir, { services: ['shell', 'auth'], commands: ['cred'] });
    const entry = buildAiosShellMcpServer({ rootDir });
    const upstream = unwrapAiosMcpProxyEntry(entry);
    assert.equal(upstream.command, binary);
    assert.deepEqual(upstream.args, ['shell']);
    assert.equal(entry.env.AIOS_MCP_PROXY, '1');
    assert.deepEqual(buildShellMcpServer(rootDir), entry);
    const codex = buildManagedCodexConfig({ rootDir });
    assert.ok(codex.includes(JSON.stringify(binary)));
    assert.ok(codex.includes('"shell"'));
    const opencode = JSON.parse(migrateOneMcpOpencodeJson(path.join(rootDir, 'opencode.json'), rootDir).nextRaw);
    assert.deepEqual(opencode.mcp['aios-shell'].command.slice(-2), [binary, 'shell']);
    assert.equal(opencode.mcp['aios-shell'].environment.AIOS_MCP_PROXY, '1');
    const toml = migrateOneMcpToml(path.join(rootDir, 'config.toml'), rootDir).nextRaw;
    const section = toml.slice(toml.indexOf('[mcp_servers.aios-shell]'));
    const args = JSON.parse(/^args = (.+)$/mu.exec(section)[1]);
    assert.deepEqual(args.slice(-2), [binary, 'shell']);
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('unbuilt installations retain their existing Node shell entry and workspace', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-fallback-'));
  try {
    const entry = buildAiosShellMcpServer({ rootDir, workspaceRoot: '/workspace/example' });
    const upstream = unwrapAiosMcpProxyEntry(entry);
    assert.equal(upstream.command, process.execPath);
    assert.deepEqual(upstream.args, [path.join(rootDir, 'scripts', 'shell-mcp-server.mjs')]);
    assert.equal(entry.args[entry.args.indexOf('--workspace') + 1], '/workspace/example');
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('memory configuration selects only a binary that declares the service with a matching digest', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-memory-config-'));
  try {
    const binary = path.join(rootDir, 'dist', 'native', process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const content = 'native runtime fixture';
    const fallback = { command: 'node', args: [path.join(rootDir, 'scripts', 'memory-mcp-server.mjs')] };
    mkdirSync(path.dirname(binary), { recursive: true });
    writeFileSync(binary, content, { mode: 0o755 });
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'old Shell-only binary cannot advertise memory');

    const manifest = path.join(path.dirname(binary), 'capabilities.json');
    const declaration = {
      schemaVersion: 1, runtime: 'aios-native', services: ['memory', 'shell', 'auth'], commands: ['cred'],
      binarySha256: createHash('sha256').update(content).digest('hex'),
    };
    writeFileSync(manifest, JSON.stringify(declaration));
    assert.deepEqual(resolveMemoryRuntime(rootDir), { command: binary, args: ['memory'] });
    assert.deepEqual(buildAiosPiMcpServers({ aiosRoot: rootDir })['aios-memory'], {
      command: binary, args: ['memory'], lifecycle: 'lazy',
    });
    const codex = buildManagedCodexConfig({ rootDir });
    const section = codex.slice(codex.indexOf('[mcp_servers.aios-memory]'));
    assert.ok(section.includes(`command = ${JSON.stringify(binary)}`));
    assert.match(section, /args = \["memory"\]/u);
    assert.ok(section.includes('AIOS_WORKSPACE_ROOT'), 'native selection preserves the workspace contract');
    assert.doesNotMatch(section, /^cwd\s*=/mu);

    writeFileSync(binary, `${content} replaced`);
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'stale manifest must not enable an unknown service');
    writeFileSync(binary, content);
    writeFileSync(manifest, JSON.stringify({ ...declaration, services: ['shell'] }));
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback);
    writeFileSync(manifest, '{malformed');
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback);
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('proxy configuration requires its own bound capability and preserves upstream argv and environment', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-proxy-config-'));
  try {
    const binary = path.join(rootDir, 'dist', 'native', process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const content = 'native proxy fixture';
    mkdirSync(path.dirname(binary), { recursive: true });
    writeFileSync(binary, content, { mode: 0o755 });
    const options = { rootDir, workspaceRoot: 'workspace with spaces', host: 'fixture-host', upstream: { command: 'upstream tool', args: ['--value', 'literal & | $(text)'], env: { FIXTURE_VALUE: '中文' } } };
    const old = buildAiosMcpProxyServer(options);
    assert.equal(old.command, process.execPath);
    const manifest = path.join(path.dirname(binary), 'capabilities.json');
    const declaration = { schemaVersion: 1, runtime: 'aios-native', services: ['shell', 'proxy'], binarySha256: createHash('sha256').update(content).digest('hex') };
    writeFileSync(manifest, JSON.stringify(declaration));
    const entry = buildAiosMcpProxyServer(options);
    assert.equal(entry.command, binary);
    assert.deepEqual(entry.args, ['proxy', '--workspace', options.workspaceRoot, '--host', options.host, '--', options.upstream.command, ...options.upstream.args]);
    assert.deepEqual(unwrapAiosMcpProxyEntry(entry), { type: 'stdio', ...options.upstream, env: entry.env });
    assert.equal(entry.env.FIXTURE_VALUE, '中文');
    assert.equal(entry.env.AIOS_MCP_PROXY, '1');
    assert.equal(isAiosMcpProxyEntry(entry, rootDir), true);
    assert.equal(isAiosMcpProxyEntry({ command: 'unrelated-tool', args: ['proxy'] }, rootDir), false);
    for (const [name, format, namespace, payload] of [
      ['proxy.json', 'json', 'mcpServers', { mcpServers: { fixture: entry } }],
      ['proxy-opencode.json', 'opencode-json', 'mcp', { mcp: { fixture: { command: [entry.command, ...entry.args], environment: entry.env } } }],
    ]) {
      const file = path.join(rootDir, name);
      writeFileSync(file, JSON.stringify(payload));
      assert.equal(inspectMcpProxyTarget(file, { alias: 'fixture', rootDir, format, namespace }).proxied, true);
    }
    const toml = path.join(rootDir, 'proxy.toml');
    writeFileSync(toml, `[mcp_servers.fixture]\ncommand = ${JSON.stringify(entry.command)}\nargs = ${JSON.stringify(entry.args)}\n`);
    assert.equal(inspectMcpProxyTarget(toml, { alias: 'fixture', rootDir, format: 'toml' }).proxied, true);
    writeFileSync(binary, `${content} replaced`);
    assert.equal(buildAiosMcpProxyServer(options).command, process.execPath, 'stale digest cannot select native proxy');
    writeFileSync(binary, content);
    writeFileSync(manifest, JSON.stringify({ ...declaration, services: ['shell'] }));
    assert.equal(buildAiosMcpProxyServer(options).command, process.execPath, 'Shell declaration does not imply proxy');
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('memory selection validates declared ICU manifest and payloads while keeping independent services available', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-assets-config-'));
  try {
    const directory = path.join(rootDir, 'dist', 'native');
    const binary = path.join(directory, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const bundle = path.join(directory, 'icu', 'fixture');
    const digest = value => createHash('sha256').update(value).digest('hex');
    mkdirSync(bundle, { recursive: true });
    writeFileSync(binary, 'native with declared assets', { mode: 0o755 });
    const declaration = {
      schemaVersion: 1, runtime: 'aios-native', services: ['memory', 'proxy', 'shell'], binarySha256: digest('native with declared assets'),
      nativeDependencies: { icu: { services: ['memory'], commands: ['contextdb'], manifest: 'icu/fixture/manifest.json', manifestSha256: '' } },
    };
    const manifestPath = path.join(directory, 'capabilities.json');
    const save = () => writeFileSync(manifestPath, JSON.stringify(declaration));
    save();
    const fallback = { command: 'node', args: [path.join(rootDir, 'scripts', 'memory-mcp-server.mjs')] };
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback);
    assert.equal(buildAiosMcpProxyServer({ rootDir, upstream: { command: 'external', args: [] } }).command, binary);
    const files = {};
    for (const name of ['data', 'common', 'i18n', 'license']) {
      const payload = `fixture-${name}`;
      files[name] = { name, sha256: digest(payload) };
      writeFileSync(path.join(bundle, name), payload);
    }
    const manifest = JSON.stringify({ schemaVersion: 1, files });
    writeFileSync(path.join(bundle, 'manifest.json'), manifest);
    declaration.nativeDependencies.icu.manifestSha256 = digest(manifest);
    save();
    assert.deepEqual(resolveMemoryRuntime(rootDir), { command: binary, args: ['memory'] });
    writeFileSync(path.join(bundle, 'data'), 'changed payload');
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'modified runtime data cannot select memory');
    writeFileSync(path.join(bundle, 'data'), 'fixture-data');
    writeFileSync(path.join(bundle, 'manifest.json'), manifest + '\n');
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'modified dependency manifest cannot select memory');
    declaration.nativeDependencies.icu.manifest = '../outside/manifest.json';
    save();
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'dependency paths remain within the native artifact');
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});
