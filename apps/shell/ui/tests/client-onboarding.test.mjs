import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const read = (relative) => fs.readFileSync(new URL(`../${relative}`, import.meta.url), 'utf8');

test('client onboarding keeps the next action visible after preview and install', () => {
  const source = read('src/components/console/clients/client-integration.tsx');
  assert.match(source, /setup\.completed\.client\.message/u);
  assert.match(source, /setup\.completed\.runtime\.message/u);
  assert.match(source, /onDone\?\.\(\)/u);
  assert.match(source, /RecoveryNotice/u);
  assert.doesNotMatch(source, /<p role="alert" className="text-xs leading-6 text-rex-danger">\{failure\}/u);
});

test('missing clients show an actionable refresh path instead of a disabled injection button', () => {
  const source = read('src/components/console/clients/client-management.tsx');
  assert.match(source, /先安装一个支持的 Agent/u);
  assert.match(source, /刷新客户端状态/u);
  assert.match(source, /onDone=\{\(\) => void state\.reload\(\)\}/u);
  assert.doesNotMatch(source, /<Button disabled>\{t\("一键注入 AIOS"\)\}<\/Button>/u);
  assert.doesNotMatch(source, /AIOS 只管理已安装的 Agent/u);
});

test('home keeps one primary injection action and drops the copy-prompt distraction', () => {
  const source = read('src/components/console/flows/home/task-workbench.tsx');
  assert.match(source, /home\.injectAios/u);
  assert.doesNotMatch(source, /home\.copyPrompt/u);
  assert.doesNotMatch(source, /navigator\.clipboard/u);
});
