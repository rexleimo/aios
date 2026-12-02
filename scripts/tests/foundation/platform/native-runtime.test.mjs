import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { buildAiosMcpProxyServer, buildAiosShellMcpServer, isAiosMcpProxyEntry, unwrapAiosMcpProxyEntry } from '../../../lib/foundation/interception/transport/mcp/proxy/proxy-config.mjs';
import { inspectMcpProxyTarget } from '../../../lib/foundation/interception/transport/mcp/proxy/proxy-inspector.mjs';
import { buildBrowserMcpServer, buildShellMcpServer } from '../../../lib/tooling/components/browser/mcp/mcp-server-builders.mjs';
import { buildManagedCodexConfig } from '../../../lib/clients/native/distribution/emitters/codex-config.mjs';
import { migrateOneMcpOpencodeJson } from '../../../lib/tooling/components/browser/mcp/formats/mcp-opencode.mjs';
import { migrateOneMcpToml } from '../../../lib/tooling/components/browser/mcp/formats/mcp-toml.mjs';
import { resolveBrowserRuntime, resolveCliRuntime, resolveContextDbRuntime, resolveGatewayRuntime, resolveMemoCliRuntime, resolveMemoryRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';
import { buildAiosPiMcpServers } from '../../../lib/tooling/components/integrations/pi/mcp-adapter.mjs';
import { authenticateArtifact } from './native/compat/auth/fixtures/artifact.mjs';

test('shell configuration selects the installed Go runtime directly without the deprecated proxy', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-config-'));
  try {
    const binary = path.join(rootDir, 'dist', 'native', process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    mkdirSync(path.dirname(binary), { recursive: true });
    writeFileSync(binary, '', { mode: 0o755 });
    authenticateArtifact(rootDir, { services: ['shell', 'auth'], commands: ['cred'] });
    const entry = buildAiosShellMcpServer({ rootDir });
    assert.equal(entry.command, binary);
    assert.deepEqual(entry.args, ['shell']);
    assert.equal(entry.env, undefined);
    assert.equal(isAiosMcpProxyEntry(entry, rootDir), false);
    assert.deepEqual(buildShellMcpServer(rootDir), entry);
    const codex = buildManagedCodexConfig({ rootDir });
    const codexShell = codex.slice(codex.indexOf('[mcp_servers.aios-shell]'), codex.indexOf('[mcp_servers.aios-memory]'));
    assert.ok(codexShell.includes(`command = ${JSON.stringify(binary)}`));
    assert.match(codexShell, /args = \["shell"\]/u);
    assert.doesNotMatch(codexShell, /AIOS_MCP_PROXY/u);
    const opencode = JSON.parse(migrateOneMcpOpencodeJson(path.join(rootDir, 'opencode.json'), rootDir).nextRaw);
    assert.deepEqual(opencode.mcp['aios-shell'].command, [binary, 'shell']);
    assert.equal(opencode.mcp['aios-shell'].environment.AIOS_MCP_PROXY, undefined);
    const toml = migrateOneMcpToml(path.join(rootDir, 'config.toml'), rootDir).nextRaw;
    const section = toml.slice(toml.indexOf('[mcp_servers.aios-shell]'));
    assert.ok(section.includes(`command = ${JSON.stringify(binary)}`));
    assert.deepEqual(JSON.parse(/^args = (.+)$/mu.exec(section)[1]), ['shell']);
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

test('proxy configuration uses JS proxy fallback and still recognizes legacy native proxy entries', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-proxy-config-'));
  try {
    const binary = path.join(rootDir, 'dist', 'native', process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const content = 'native proxy fixture';
    mkdirSync(path.dirname(binary), { recursive: true });
    writeFileSync(binary, content, { mode: 0o755 });
    const options = { rootDir, workspaceRoot: 'workspace with spaces', host: 'fixture-host', upstream: { command: 'upstream tool', args: ['--value', 'literal & | $(text)'], env: { FIXTURE_VALUE: '中文' } } };
    const entry = buildAiosMcpProxyServer(options);
    assert.equal(entry.command, process.execPath);
    assert.deepEqual(entry.args, [path.join(rootDir, 'scripts', 'aios-mcp-proxy.mjs'), '--workspace', options.workspaceRoot, '--host', options.host, '--', options.upstream.command, ...options.upstream.args]);
    assert.deepEqual(unwrapAiosMcpProxyEntry(entry), { type: 'stdio', ...options.upstream, env: entry.env });
    assert.equal(entry.env.FIXTURE_VALUE, '中文');
    assert.equal(entry.env.AIOS_MCP_PROXY, '1');
    assert.equal(isAiosMcpProxyEntry(entry, rootDir), true);
    assert.equal(isAiosMcpProxyEntry({ command: binary, args: ['proxy', '--', 'upstream'] }, rootDir), true);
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
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('memory selection validates optional declared nativeDependencies manifest while keeping pure-Go zero-dependency selection working', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-assets-config-'));
  try {
    const directory = path.join(rootDir, 'dist', 'native');
    const binary = path.join(directory, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const bundle = path.join(directory, 'assets', 'fixture');
    const digest = value => createHash('sha256').update(value).digest('hex');
    mkdirSync(bundle, { recursive: true });
    writeFileSync(binary, 'native with declared assets', { mode: 0o755 });
    const declaration = {
      schemaVersion: 1, runtime: 'aios-native', services: ['memory', 'shell'], binarySha256: digest('native with declared assets'),
      nativeDependencies: { dictionary: { services: ['memory'], commands: ['contextdb'], manifest: 'assets/fixture/manifest.json', manifestSha256: '' } },
    };
    const manifestPath = path.join(directory, 'capabilities.json');
    const save = () => writeFileSync(manifestPath, JSON.stringify(declaration));
    save();
    const fallback = { command: 'node', args: [path.join(rootDir, 'scripts', 'memory-mcp-server.mjs')] };
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback);
    assert.equal(buildAiosShellMcpServer({ rootDir }).command, binary);
    const files = {};
    for (const name of ['data', 'license']) {
      const payload = `fixture-${name}`;
      files[name] = { name, sha256: digest(payload) };
      writeFileSync(path.join(bundle, name), payload);
    }
    const manifest = JSON.stringify({ schemaVersion: 1, files });
    writeFileSync(path.join(bundle, 'manifest.json'), manifest);
    declaration.nativeDependencies.dictionary.manifestSha256 = digest(manifest);
    save();
    assert.deepEqual(resolveMemoryRuntime(rootDir), { command: binary, args: ['memory'] });
    writeFileSync(path.join(bundle, 'data'), 'changed payload');
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'modified runtime data cannot select memory');
    writeFileSync(path.join(bundle, 'data'), 'fixture-data');
    writeFileSync(path.join(bundle, 'manifest.json'), manifest + '\n');
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'modified dependency manifest cannot select memory');
    declaration.nativeDependencies.dictionary.manifest = '../outside/manifest.json';
    save();
    assert.deepEqual(resolveMemoryRuntime(rootDir), fallback, 'dependency paths remain within the native artifact');
    delete declaration.nativeDependencies;
    save();
    assert.deepEqual(resolveMemoryRuntime(rootDir), { command: binary, args: ['memory'] }, 'pure-Go native runtime requires no external ICU dependency');
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('memo CLI resolver requires a verified binary declaring both memory service and cli command', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-memo-cli-config-'));
  try {
    assert.equal(resolveMemoCliRuntime(rootDir), null, 'absent binary returns null');
    const binary = path.join(rootDir, 'dist', 'native', process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const content = 'native memo cli fixture';
    mkdirSync(path.dirname(binary), { recursive: true });
    writeFileSync(binary, content, { mode: 0o755 });
    const manifest = path.join(path.dirname(binary), 'capabilities.json');
    const base = {
      schemaVersion: 1, runtime: 'aios-native', services: ['memory', 'shell'], commands: ['cli'],
      binarySha256: createHash('sha256').update(content).digest('hex'),
    };
    writeFileSync(manifest, JSON.stringify(base));
    assert.deepEqual(resolveMemoCliRuntime(rootDir), { command: binary, args: ['cli', 'memo'] });
    writeFileSync(manifest, JSON.stringify({ ...base, commands: ['memory'] }));
    assert.equal(resolveMemoCliRuntime(rootDir), null, 'binary without cli command cannot serve memo CLI');
    writeFileSync(manifest, JSON.stringify({ ...base, services: ['shell'] }));
    assert.equal(resolveMemoCliRuntime(rootDir), null, 'binary without memory service cannot serve memo CLI');
    writeFileSync(manifest, JSON.stringify({ ...base, binarySha256: '0'.repeat(64) }));
    assert.equal(resolveMemoCliRuntime(rootDir), null, 'digest mismatch cannot serve memo CLI');
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('contextdb resolver selects only a verified native runtime declaring contextdb and throws when missing', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-contextdb-resolve-'));
  try {
    assert.throws(
      () => resolveContextDbRuntime(rootDir),
      /Native ContextDB runtime unavailable/u,
      'missing native binary must throw instead of falling back to TypeScript'
    );
    const directory = path.join(rootDir, 'dist', 'native', `${process.platform}-${process.arch}`);
    const binary = path.join(directory, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    mkdirSync(directory, { recursive: true });
    writeFileSync(binary, 'native contextdb fixture', { mode: 0o755 });
    const manifestPath = path.join(directory, 'capabilities.json');
    const writeManifest = (commands) => writeFileSync(manifestPath, JSON.stringify({
      schemaVersion: 1,
      runtime: 'aios-native',
      platform: process.platform,
      arch: process.arch,
      services: ['shell'],
      commands,
      binarySha256: createHash('sha256').update('native contextdb fixture').digest('hex'),
    }));
    writeManifest(['cli']);
    assert.throws(() => resolveContextDbRuntime(rootDir), /Native ContextDB runtime unavailable/u);
    writeManifest(['cli', 'contextdb']);
    assert.deepEqual(resolveContextDbRuntime(rootDir), { command: binary, args: ['contextdb'] });
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('browser resolver and client emitters select verified aios-native browser and fall back cleanly when absent', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-browser-config-'));
  try {
    const fallback = { command: 'node', args: [path.join(rootDir, 'scripts', 'run-local-browser-mcp.mjs')] };
    assert.deepEqual(resolveBrowserRuntime(rootDir), fallback, 'absent binary falls back to local launcher');
    assert.deepEqual(resolveBrowserRuntime(rootDir, { nodeCommand: '/custom/node' }), {
      command: '/custom/node',
      args: [path.join(rootDir, 'scripts', 'run-local-browser-mcp.mjs')],
    });

    const binary = path.join(rootDir, 'dist', 'native', process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const content = 'native browser runtime fixture';
    mkdirSync(path.dirname(binary), { recursive: true });
    writeFileSync(binary, content, { mode: 0o755 });
    const manifest = path.join(path.dirname(binary), 'capabilities.json');
    const base = {
      schemaVersion: 1, runtime: 'aios-native', services: ['auth', 'shell'], commands: ['cred'],
      binarySha256: createHash('sha256').update(content).digest('hex'),
    };
    writeFileSync(manifest, JSON.stringify(base));
    assert.deepEqual(resolveBrowserRuntime(rootDir), fallback, 'binary without browser service falls back');

    writeFileSync(manifest, JSON.stringify({ ...base, services: ['auth', 'browser', 'shell'] }));
    assert.deepEqual(resolveBrowserRuntime(rootDir), { command: binary, args: ['browser'] });
    const built = buildBrowserMcpServer(rootDir);
    assert.equal(built.command, binary);
    assert.deepEqual(built.args, ['browser']);
    assert.equal('cwd' in built, false);
    assert.deepEqual(buildAiosPiMcpServers({ aiosRoot: rootDir, browserRuntime: true })['mcp-browser-use'], {
      command: binary, args: ['browser'], lifecycle: 'lazy',
    });

    const codex = buildManagedCodexConfig({ rootDir });
    const codexBrowser = codex.slice(codex.indexOf('[mcp_servers.mcp-browser-use]'), codex.indexOf('[mcp_servers.aios-auth-tools]'));
    assert.ok(codexBrowser.includes(`command = ${JSON.stringify(binary)}`));
    assert.match(codexBrowser, /args = \["browser"\]/u);

    const opencode = JSON.parse(migrateOneMcpOpencodeJson(path.join(rootDir, 'opencode.json'), rootDir).nextRaw);
    assert.deepEqual(opencode.mcp['mcp-browser-use'].command, [binary, 'browser']);

    const toml = migrateOneMcpToml(path.join(rootDir, 'config.toml'), rootDir).nextRaw;
    const tomlBrowser = toml.slice(toml.indexOf('[mcp_servers.mcp-browser-use]'), toml.indexOf('[mcp_servers.aios-auth-tools]'));
    assert.ok(tomlBrowser.includes(`command = ${JSON.stringify(binary)}`));
    assert.match(tomlBrowser, /args = \["browser"\]/u);
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('gateway resolver requires a verified native runtime declaring gateway service and throws when absent', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-gateway-resolve-'));
  try {
    assert.throws(
      () => resolveGatewayRuntime(rootDir),
      /Native Gateway runtime unavailable/u,
      'missing native binary must throw instead of falling back to JS'
    );
    const directory = path.join(rootDir, 'dist', 'native', `${process.platform}-${process.arch}`);
    const binary = path.join(directory, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const content = 'native gateway fixture';
    mkdirSync(directory, { recursive: true });
    writeFileSync(binary, content, { mode: 0o755 });
    const manifestPath = path.join(directory, 'capabilities.json');
    const writeManifest = (services, sha = createHash('sha256').update(content).digest('hex')) => writeFileSync(manifestPath, JSON.stringify({
      schemaVersion: 1,
      runtime: 'aios-native',
      platform: process.platform,
      arch: process.arch,
      services,
      commands: ['gateway'],
      binarySha256: sha,
    }));
    writeManifest(['shell', 'browser']);
    assert.throws(() => resolveGatewayRuntime(rootDir), /Native Gateway runtime unavailable/u);
    writeManifest(['shell', 'gateway'], '0'.repeat(64));
    assert.throws(() => resolveGatewayRuntime(rootDir), /Native Gateway runtime unavailable/u);
    writeManifest(['shell', 'gateway']);
    assert.deepEqual(resolveGatewayRuntime(rootDir), { command: binary, args: ['gateway'] });
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});

test('CLI resolver returns verified native binary metadata when cli command is declared and null otherwise', () => {
  const rootDir = mkdtempSync(path.join(os.tmpdir(), 'aios-native-cli-resolve-'));
  try {
    assert.equal(resolveCliRuntime(rootDir), null, 'absent binary returns null');
    const target = `${process.platform}-${process.arch}`;
    const directory = path.join(rootDir, 'dist', 'native', target);
    const binary = path.join(directory, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    const content = 'native cli fixture';
    mkdirSync(directory, { recursive: true });
    writeFileSync(binary, content, { mode: 0o755 });
    const manifestPath = path.join(directory, 'capabilities.json');
    const writeManifest = (commands, sha = createHash('sha256').update(content).digest('hex')) => writeFileSync(manifestPath, JSON.stringify({
      schemaVersion: 1,
      runtime: 'aios-native',
      platform: process.platform,
      arch: process.arch,
      services: ['shell'],
      commands,
      binarySha256: sha,
    }));
    writeManifest(['contextdb']);
    assert.equal(resolveCliRuntime(rootDir), null, 'binary without cli command returns null');
    writeManifest(['cli'], '0'.repeat(64));
    assert.equal(resolveCliRuntime(rootDir), null, 'digest mismatch returns null');
    writeManifest(['cli']);
    assert.deepEqual(resolveCliRuntime(rootDir), { binary, argsPrefix: ['cli'], target });
  } finally {
    rmSync(rootDir, { recursive: true, force: true });
  }
});
