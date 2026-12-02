import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { ClientContributionError, normalizeClientContributions } from '../../../lib/clients/plugins/adapters/client.mjs';
import { readSources, removePluginIntegrations, validateIntegration, writeIntegrationIntents } from '../../../lib/clients/plugins/adapters/integration.mjs';
import { queryPluginProviders, resolveProviderEntry } from '../../../lib/clients/plugins/adapters/provider.mjs';
import { normalizePluginManifest } from '../../../lib/clients/plugins/core/manifest.mjs';

function memFs(initial = {}) {
  const store = { ...initial };
  return {
    store,
    readFileImpl: (p) => {
      if (!Object.hasOwn(store, p)) { const e = new Error('ENOENT'); e.code = 'ENOENT'; throw e; }
      return store[p];
    },
    writeFileImpl: (p, v) => { store[p] = v; },
    renameImpl: (tmp, dest) => { store[dest] = store[tmp]; delete store[tmp]; },
  };
}

const VALID = {
  displayName: 'Vendor', vendor: 'v', homepage: 'https://v.example',
  skill: { repo: 'o/r', commit: 'a'.repeat(40), skillPath: 'skills/v', sha256: 'b'.repeat(64), installName: 'v' },
  mcp: { serverName: 'v-docs', url: 'https://v.example/mcp', transport: 'http' },
};

test('adapter: 真实写盘 + sidecar 记录来源，领域对象无 __origin', () => {
  const integrationsPath = path.join('/proj', 'config', 'integrations.json');
  const fsMock = memFs({ [integrationsPath]: JSON.stringify({ schemaVersion: 1, integrations: {} }) });
  const normalized = validateIntegration('vendor', VALID);
  const out = writeIntegrationIntents({
    rootDir: '/proj',
    intents: [{ id: 'vendor', normalized, source: 'plug-1' }],
    ...fsMock,
  });
  assert.deepEqual(out.written, ['vendor']);
  const doc = JSON.parse(fsMock.store[integrationsPath]);
  assert.ok(doc.integrations.vendor);
  assert.equal(doc.integrations.vendor.__origin, undefined, '领域对象无污染');
  assert.deepEqual(readSources({ rootDir: '/proj', readFileImpl: fsMock.readFileImpl }), { vendor: 'plug-1' });
});

test('adapter: 卸载只删该插件投影，保留手工条目', () => {
  const integrationsPath = path.join('/proj', 'config', 'integrations.json');
  const sourcesPath = path.join('/proj', 'config', 'plugin-integration-sources.json');
  const fsMock = memFs({
    [integrationsPath]: JSON.stringify({
      schemaVersion: 1,
      integrations: { manual: VALID, fromPlug: VALID, fromOther: VALID },
    }),
    [sourcesPath]: JSON.stringify({ fromPlug: 'plug-1', fromOther: 'plug-2' }),
  });
  const out = removePluginIntegrations({ rootDir: '/proj', pluginId: 'plug-1', ...fsMock });
  assert.deepEqual(out.removed, ['fromPlug']);
  const doc = JSON.parse(fsMock.store[integrationsPath]);
  assert.ok(doc.integrations.manual, '手工条目保留');
  assert.ok(doc.integrations.fromOther, '其它插件保留');
  assert.equal(doc.integrations.fromPlug, undefined);
});

test('adapter: 硬门缺 sha256 抛错', () => {
  assert.throws(() => validateIntegration('bad', { ...VALID, skill: { ...VALID.skill, sha256: 'short' } }), /sha256/iu);
});

test('client: 校验与归一化，缺省 mode=inplace', () => {
  const out = normalizeClientContributions([{ id: 'claude', baseUrlKey: 'env.X' }, { id: 'codex', mode: 'isolated' }]);
  assert.equal(out[0].mode, 'inplace');
  assert.equal(out[1].mode, 'isolated');
});

test('client: 非法 mode 被拒', () => {
  assert.throws(() => normalizeClientContributions([{ id: 'claude', mode: 'evil' }]), ClientContributionError);
});

test('manifest 接受 clients contribution（单一事实源）', () => {
  const m = normalizePluginManifest({ schemaVersion: 1, id: 'x', version: '1.0.0', contributes: { clients: [{ id: 'claude' }] } });
  assert.equal(m.contributes.clients[0].id, 'claude');
});

test('provider adapter: 相对 dir 解析插件脚本路径', () => {
  const p = resolveProviderEntry({ rootDir: '/proj', plugin: 'p', dir: 'examples/p', entry: 'provider.mjs' });
  assert.equal(p.ok, true);
  assert.equal(p.value, path.join('/proj', 'examples', 'p', 'provider.mjs'));
});

test('provider adapter: 无 dir 退回 plugin id；缺 entry 返回 err', () => {
  const p = resolveProviderEntry({ rootDir: '/proj', plugin: 'p', entry: 'provider.mjs' });
  assert.equal(p.value, path.join('/proj', 'p', 'provider.mjs'));
  const missing = resolveProviderEntry({ rootDir: '/proj', plugin: 'p', entry: '' });
  assert.equal(missing.ok, false);
});

test('provider adapter: 真实子进程 RPC 读插件声明的 provider 数据', async () => {
  const repoRoot = path.resolve(import.meta.dirname, '../../../..');
  const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-provider-adapter-'));
  const prevRoot = process.env.AIOS_PROJECT_ROOT;
  try {
    fs.mkdirSync(path.join(tmpRoot, 'examples', 'hello-plugin'), { recursive: true });
    fs.copyFileSync(
      path.join(repoRoot, 'examples', 'hello-plugin', 'provider.mjs'),
      path.join(tmpRoot, 'examples', 'hello-plugin', 'provider.mjs'),
    );
    fs.mkdirSync(path.join(tmpRoot, 'memory', 'specs'), { recursive: true });
    fs.writeFileSync(
      path.join(tmpRoot, 'memory', 'specs', 'model-registry.json'),
      JSON.stringify({ providers: { demo: {} }, models: { 'demo-model': { provider: 'demo' } } }),
      'utf8',
    );
    process.env.AIOS_PROJECT_ROOT = tmpRoot;
    const result = await queryPluginProviders({
      rootDir: tmpRoot,
      sources: [{ plugin: 'hello-plugin', dir: 'examples/hello-plugin', entry: 'provider.mjs' }],
      method: 'models',
    });
    assert.equal(result[0].ok, true);
    assert.ok(result[0].data.length > 0);
  } finally {
    if (prevRoot === undefined) delete process.env.AIOS_PROJECT_ROOT;
    else process.env.AIOS_PROJECT_ROOT = prevRoot;
    fs.rmSync(tmpRoot, { recursive: true, force: true });
  }
});
