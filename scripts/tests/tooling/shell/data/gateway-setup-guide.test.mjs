import assert from 'node:assert/strict';
import test from 'node:test';

import { deriveSetupGuide } from '../../../../../apps/shell/ui/src/lib/gateway-setup-guide.mjs';

const status = (patch = {}) => ({
  running: false, managed: true, stale: false, ready: false,
  configuredModelCount: 0, port: 49171,
  clients: [{ client: 'claude', connected: false }, { client: 'codex', connected: false }],
  ...patch,
});

const stateOf = (guide, key) => guide.steps.find((step) => step.key === key).state;

test('next action resolves the actual blocker before suggesting client writes', () => {
  const live = status({ running: true, ready: true, configuredModelCount: 2, readyModels: 2 });
  assert.equal(deriveSetupGuide({ ...live, defaultRouteReady: false }).kind, 'assignment');
  assert.equal(deriveSetupGuide({ ...live, needsReload: true }).kind, 'reload');
  assert.equal(deriveSetupGuide({ ...live, needsReload: true, managed: false }).kind, 'external');
  assert.equal(deriveSetupGuide(live, { error: 'offline' }).kind, 'retry');
  assert.equal(deriveSetupGuide(live, { dirty: true }).kind, 'draft');
  assert.equal(deriveSetupGuide({ ...live, configuredRevision: null }).kind, 'retry');
  assert.equal(deriveSetupGuide({ ...status(), configuredProviderCount: 0 }).kind, 'providers');
  assert.equal(deriveSetupGuide({ ...status(), configuredProviderCount: 1 }).kind, 'models');
  assert.equal(deriveSetupGuide({ ...live, defaultRouteReady: false, clients: [{ connected: true, target: 'model:fixed' }] }).kind, 'ready');
});

test('next step tells users to choose a default instead of adding another source', () => {
  const live = status({ running: true, ready: true, configuredModelCount: 2, defaultRouteReady: false });
  const guide = deriveSetupGuide(live);
  assert.equal(guide.steps.find(step => step.state === 'next').title, '选择默认模型');
  assert.equal(guide.nextAction.label, '设置默认模型');
  const saved = deriveSetupGuide({ ...live, needsReload: true });
  assert.equal(saved.steps.find(step => step.state === 'next').title, '加载已保存的配置');
  const staged = deriveSetupGuide(live, { dirty: true });
  assert.equal(staged.nextAction.label, '查看修改');
  assert.equal(staged.steps.filter(step => step.state === 'next').length, 0);
});

test('guide configures the source before starting the listener and connecting', () => {
  const guide = deriveSetupGuide(status());
  assert.deepEqual(guide.steps.map((step) => step.key), ['models', 'start', 'connect']);
});

test('pending read shows a loading action without claiming any state', () => {
  const guide = deriveSetupGuide(null, { pending: true });
  assert.equal(guide.kind, 'loading');
  assert.equal(guide.nextAction.label, '读取状态中');
  assert.ok(guide.steps.every((step) => step.state === 'todo'), 'nothing is claimed done before the read resolves');
});

test('cold start guides to start the gateway first', () => {
  const guide = deriveSetupGuide(status());
  assert.equal(guide.kind, 'start');
  assert.equal(guide.nextAction.label, '立即启动网关');
  assert.equal(stateOf(guide, 'start'), 'next');
  assert.equal(stateOf(guide, 'models'), 'todo');
  assert.equal(stateOf(guide, 'connect'), 'todo');
});

test('running but no configured models guides to providers', () => {
  const guide = deriveSetupGuide(status({ running: true, ready: false, configuredModelCount: 0 }));
  assert.equal(guide.kind, 'providers');
  assert.equal(stateOf(guide, 'start'), 'done');
  assert.equal(stateOf(guide, 'models'), 'next');
  assert.equal(stateOf(guide, 'connect'), 'todo');
});

test('models saved but not loaded (e.g. missing credentials) still points to providers, not connect', () => {
  const guide = deriveSetupGuide(status({ running: true, ready: false, code: 'PROVIDER_CREDENTIALS_MISSING', configuredModelCount: 1 }));
  assert.equal(guide.kind, 'providers');
  assert.equal(guide.nextAction.label, '配置模型来源');
  assert.match(guide.steps.find((step) => step.key === 'models').detail, /尚未加载/u);
  assert.equal(stateOf(guide, 'connect'), 'todo', 'never connect clients before the gateway can route');
});

test('ready with loaded models but no clients guides to connection', () => {
  const guide = deriveSetupGuide(status({ running: true, ready: true, configuredModelCount: 2 }));
  assert.equal(guide.kind, 'connect');
  assert.equal(guide.nextAction.label, '接入第一个客户端');
  assert.equal(stateOf(guide, 'start'), 'done');
  assert.equal(stateOf(guide, 'models'), 'done');
  assert.equal(stateOf(guide, 'connect'), 'next');
});

test('everything loaded and connected reports ready with all steps done', () => {
  const guide = deriveSetupGuide(status({
    running: true, ready: true, configuredModelCount: 2,
    clients: [{ client: 'claude', connected: true }, { client: 'codex', connected: false }],
  }));
  assert.equal(guide.kind, 'ready');
  assert.equal(guide.nextAction.label, '');
  assert.ok(guide.steps.every((step) => step.state === 'done'));
  assert.equal(guide.connected, 1);
});

test('stale process is treated as not running, so the guide does not claim the gateway is up', () => {
  const guide = deriveSetupGuide(status({ running: true, stale: true, ready: true, configuredModelCount: 1 }));
  assert.equal(guide.kind, 'start');
  assert.equal(guide.nextAction.label, '立即启动网关');
  assert.equal(stateOf(guide, 'start'), 'next');
});
