import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const read = (relative) => fs.readFileSync(new URL(`../${relative}`, import.meta.url), 'utf8');

test('activity and client detail pages expose a way forward', () => {
  const workspace = read('src/components/console/console-workspace.tsx');
  const home = read('src/components/console/home-workspace.tsx');
  assert.match(workspace, /shell\.startWork/u);
  assert.match(workspace, /navigate\('home'\)/u);
  assert.match(home, /ClientIntegration/u);
  assert.match(home, /返回客户端列表/u);
  assert.match(home, /navigate\('tools'\)/u);
});

test('diagnostics and local-agent failures keep recovery actions visible', () => {
  const workspace = read('src/components/console/console-workspace.tsx');
  const localAgent = read('src/components/console/resources/local-agent-panel.tsx');
  assert.match(workspace, /recovery\.diagnostics\.title/u);
  assert.match(workspace, /window\.location\.reload\(\)/u);
  assert.match(localAgent, /RecoveryNotice/u);
  assert.match(localAgent, /onRetry=\{refresh\}/u);
});

test('routing client overview does not strand an empty client list', () => {
  const source = read('src/components/console/model-routing/agent-overview.tsx');
  assert.match(source, /没有可展示的客户端/u);
  assert.match(source, /去 Agent 客户端/u);
  assert.match(source, /navigate\('tools'\)/u);
});
