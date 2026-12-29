import assert from 'node:assert/strict';
import path from 'node:path';
import test, { after, before } from 'node:test';
import { build } from 'esbuild';
import { browserRuntime } from './gateway-fixture.mjs';

const ui = path.resolve(import.meta.dirname, '../../../../../apps/shell/ui');
let bundle;
let browser;

before(async () => {
  const runtime = await browserRuntime();
  if (!runtime) return;
  const result = await build({
    stdin: {
      contents: `import React from 'react';
        import { createRoot } from 'react-dom/client';
        import { BotProvider } from './src/components/console/flows/home/bot/provider';
        import { Composer } from './src/components/console/flows/home/bot/composer';
        const root = createRoot(document.getElementById('root'));
        root.render(React.createElement(BotProvider, {
          workspace: '/fixture', storageId: '/fixture', active: true, activity: false, navigate() {},
        }, React.createElement(Composer)));`,
      resolveDir: ui,
      sourcefile: 'bot-acceleration.tsx',
    },
    bundle: true,
    write: false,
    platform: 'browser',
    format: 'iife',
    jsx: 'automatic',
    define: { 'process.env.NODE_ENV': '"test"' },
  });
  bundle = result.outputFiles[0].text;
  browser = await runtime.chromium.launch({ executablePath: runtime.executablePath });
});

after(async () => { await browser?.close(); });

const desk = acceleration => ({
  threads: [], selected: undefined, models: ['default'],
  workers: [{ id: 'fixture', admitted: true, source: 'config' }],
  acceleration,
  inbox: [], schedules: [], plugins: [], notes: [],
});

async function fixture(t) {
  if (!browser) return t.skip('Chrome/Playwright is unavailable');
  const initial = desk({ enabled: false, profileId: '', workerId: '', mode: 'work', scope: 'project' });
  const enabled = desk({ enabled: true, profileId: 'fixture', workerId: 'fixture', mode: 'analysis', scope: 'project' });
  const completed = {
    ...enabled,
    selected: 'thread-1',
    threads: [{ id: 'thread-1', title: '加速任务', turns: [{
      id: 'run-1', text: '检查项目', mode: 'task', status: 'completed', workerId: 'fixture', model: 'default',
      acceleration: { enabled: true, profileId: 'fixture', workerId: 'fixture', mode: 'work', scope: 'project' },
    }] }],
  };
  const context = await browser.newContext({ locale: 'zh-CN', viewport: { width: 1200, height: 800 } });
  const page = await context.newPage();
  page.setDefaultTimeout(10_000);
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => { if (['error', 'warning'].includes(message.type())) errors.push(message.text()); });
  await page.setContent('<div id="root"></div>');
  await page.evaluate(({ initial, enabled, completed }) => {
    window.fixture = { calls: [], responses: [initial, enabled, completed], lastResponse: null };
    window.fetch = async (input, init = {}) => {
      const url = new URL(String(input), 'https://offline.invalid');
      const call = {
        url: `${url.pathname}${url.search}`,
        method: init.method || 'GET',
        body: init.body ? JSON.parse(init.body) : null,
      };
      window.fixture.calls.push(call);
      const response = window.fixture.responses.shift();
      if (!response) throw new Error('unexpected bot request');
      window.fixture.lastResponse = response;
      return Response.json(response);
    };
  }, { initial, enabled, completed });
  await page.addScriptTag({ content: bundle });
  await page.getByRole('combobox', { name: '本地加速默认', exact: true }).waitFor();
  t.after(async () => {
    const calls = await page.evaluate(() => window.fixture.calls);
    await context.close();
    assert.deepEqual(errors, [], 'the Bot composer must not emit browser errors');
    assert.equal(calls.some(call => call.url !== '/api/sessions/bot'), false, 'only the Bot bridge may be called');
  });
  return page;
}

async function calls(page) {
  return page.evaluate(() => window.fixture.calls);
}

test('GUI default acceleration and task override reach the Bot desk as separate controls', async t => {
  const page = await fixture(t);
  if (!page) return;
  const defaultMode = page.getByRole('combobox', { name: '本地加速默认', exact: true });
  const taskMode = page.getByRole('combobox', { name: '本任务加速', exact: true });
  await defaultMode.selectOption('analysis');
  await page.waitForFunction(() => window.fixture.calls.some(call => call.body?.action === 'setAcceleration'));
  const defaultCall = (await calls(page)).find(call => call.body?.action === 'setAcceleration');
  assert.deepEqual(defaultCall.body.policy, {
    enabled: true, profileId: 'fixture', workerId: 'fixture', mode: 'analysis', scope: 'project',
  });
  assert.equal(await defaultMode.inputValue(), 'analysis');

  await taskMode.selectOption('work');
  assert.equal(await taskMode.inputValue(), 'work');
  await page.getByRole('textbox', { name: '给 AIOS 发消息', exact: true }).fill('检查项目');
  await page.getByRole('combobox', { name: '交互方式', exact: true }).selectOption('task');
  await page.getByRole('button', { name: '发送', exact: true }).click();
  await page.waitForFunction(() => window.fixture.calls.some(call => call.body?.action === 'send'));
  const sendCall = (await calls(page)).find(call => call.body?.action === 'send');
  assert.equal(sendCall.body.accelerationOverride, 'work');
  assert.equal(sendCall.body.mode, 'task');
  assert.equal(sendCall.body.workerId, 'fixture');
  assert.equal(sendCall.body.text, '检查项目');
  const returned = await page.evaluate(() => window.fixture.lastResponse);
  assert.equal(returned.selected, 'thread-1');
  assert.equal(returned.threads[0].turns[0].acceleration.mode, 'work');
  assert.equal(await taskMode.inputValue(), 'inherit', 'submitting clears the draft override for the next task');
});
