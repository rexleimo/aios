import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { browserRuntime, choose, gatewayFixture, noPageOverflow, visible } from './gateway-fixture.mjs';
import { runModelSourceBrowserChecks } from './helpers/model-source-workspace.mjs';
import { assign, assignmentRow, runPolicyBrowserChecks } from './routing-policy-workspace.mjs';
import { runRoutingProfileBrowserChecks } from '../groups/routing-profiles-console.mjs';
import { runAgentBrowserChecks } from './clients-resources/agent-workspace.mjs';
import { runResourceBrowserChecks } from './clients-resources/resource-workspace.mjs';

// magpie 式接入：点开某个 agent 的模型选择器，选一项即触发写入确认。
async function pickAgentModel(page, clientName, option) {
  await page.getByRole('combobox', { name: `${clientName} 接入模型` }).click();
  await page.getByRole('option', { name: option }).click();
}

async function chooseTheme(page, theme) {
  const href = page.url();
  // Draft controls are mounted only after the hydrated configuration fetch completes.
  await page.getByRole('list', { name: '全局默认分配', exact: true, includeHidden: true }).waitFor({ state: 'attached' });
  // Next's development indicator can cover this sidebar button on mobile.
  await page.getByRole('button', { name: '设置', exact: true }).press('Enter');
  const control = page.getByRole('button', { name: theme === 'dark' ? '深色' : '明亮', exact: true });
  await control.click();
  assert.equal(await control.getAttribute('aria-pressed'), 'true');
  assert.equal(await page.locator('html').getAttribute('data-rex-theme'), theme);
  await page.goBack();
  await page.waitForURL(href);
  await visible(page, page.getByRole('navigation', { name: '网关工作区' }));
}

async function runLegacyControlBrowserChecks(t, { fixture, baseUrl }) {
  await t.test('legacy connect keeps the confirmed revision and port after polling replaces status', async st => {
    const { page, state } = await fixture(st, { gatewayStatus: { running: true, ready: true } });
    await page.goto(`${baseUrl}/routing`);
    await visible(page, page.getByText('路由状态：可路由 2 个模型', { exact: true }));
    const approved = { action: 'connect', confirm: true, client: 'codex', port: 3127, expectedRevision: state.catalogHash, target: 'auto' };
    await pickAgentModel(page, 'Codex', /AIOS Auto/u);
    const dialog = page.getByRole('dialog');
    await visible(page, dialog.getByText(/http:\/\/127\.0\.0\.1:3127/));
    const confirmationText = await dialog.innerText();
    state.catalogHash = '2'.padStart(64, '0');
    Object.assign(state.gatewayStatus, { port: 4189, url: 'http://127.0.0.1:4189' });
    await page.waitForResponse(async response => response.url().endsWith('/api/model-routing/gateway')
      && response.request().method() === 'GET' && (await response.json()).configuredRevision === state.catalogHash);
    await page.locator('code[title="http://127.0.0.1:4189"]').waitFor({ state: 'attached' });
    assert.equal(await dialog.innerText(), confirmationText, 'polling must not replace the endpoint the user is confirming');
    const [response] = await Promise.all([
      page.waitForResponse(response => response.url().endsWith('/api/model-routing/gateway') && response.request().method() === 'POST'),
      dialog.getByRole('button', { name: '确认接入', exact: true }).click(),
    ]);
    assert.equal(response.status(), 409, 'the captured old revision must fail stale, never silently accept the new catalog');
    assert.deepEqual(state.gatewayActions, [approved]);
    await visible(page, page.getByText(/接入失败：fixture catalog revision changed/));
    assert.equal(state.writes.length, 0);
  });

  const cases = [
    ['missing', undefined], ['null', null], ['empty', ''], ['malformed', 'g'.repeat(64)],
    ['uppercase', 'A'.repeat(64)], ['short', 'a'.repeat(63)], ['refresh error'],
  ];
  for (const [label, configuredRevision] of cases) {
    await t.test(`legacy ${label} revision blocks connect but still permits confirmed disconnect`, async st => {
      const gatewayStatus = { running: true, ready: true, ...(label === 'refresh error' ? {} : { configuredRevision }) };
      const { page, state } = await fixture(st, { gatewayStatus });
      await page.goto(`${baseUrl}/routing`);
      await visible(page, page.getByText('路由状态：可路由 2 个模型', { exact: true }));
      if (label === 'refresh error') {
        state.failGatewayRead = 503;
        await page.waitForResponse(response => response.url().endsWith('/api/model-routing/gateway') && response.status() === 503);
        await visible(page, page.getByText('刷新失败：fixture gateway read unavailable', { exact: true }).first());
      }
      const pickers = page.getByRole('combobox', { name: /接入模型$/u });
      assert.equal(await pickers.count(), 10, 'all connectable clients get a model picker');
      for (const picker of await pickers.all()) {
        if ((await picker.innerText()).includes('断开并还原配置')) assert.equal(await picker.isDisabled(), true, 'model picker blocked by unusable catalog revision');
      }
      assert.equal(await page.getByRole('dialog').count(), 0);
      assert.deepEqual(state.gatewayActions, []);
      const disconnectPicker = page.getByRole('combobox', { name: 'Claude Code 接入模型' });
      assert.equal(await disconnectPicker.isDisabled(), false, 'safe recovery must not depend on a usable catalog revision or a successful refresh');
      await pickAgentModel(page, 'Claude Code', '断开并还原配置');
      await Promise.all([
        page.waitForResponse(response => response.url().endsWith('/api/model-routing/gateway') && response.request().method() === 'POST'),
        page.getByRole('dialog').getByRole('button', { name: '确认还原', exact: true }).click(),
      ]);
      await page.getByRole('dialog').waitFor({ state: 'detached' });
      assert.deepEqual(state.gatewayActions, [{ action: 'disconnect', confirm: true, client: 'claude' }]);
      assert.equal(state.writes.length, 0);
    });
  }
}

export async function runGatewayBrowserChecks(t, { baseUrl, token }) {
  const runtime = await browserRuntime();
  if (!runtime) {
    await t.test('gateway browser regressions', st => st.skip('Playwright Core or Chrome is unavailable'));
    return;
  }
  const browser = await runtime.chromium.launch({ executablePath: runtime.executablePath });
  t.after(() => browser.close());
  const fixture = async (st, options) => {
    const value = await gatewayFixture(browser, baseUrl, token, options);
    st.after(() => value.close());
    return value;
  };

  if (process.env.AIOS_GATEWAY_BROWSER_FOCUS === 'routing-profiles') {
    await runRoutingProfileBrowserChecks(t, { fixture, baseUrl });
    return;
  }
  if (process.env.AIOS_GATEWAY_BROWSER_FOCUS === 'gateway-control') {
    await runLegacyControlBrowserChecks(t, { fixture, baseUrl });
    return;
  }

  await runPolicyBrowserChecks(t, { fixture, baseUrl, chooseTheme });
  await runModelSourceBrowserChecks(t, { fixture, baseUrl, chooseTheme });
  await runAgentBrowserChecks(t, { fixture, baseUrl });
  await runResourceBrowserChecks(t, { fixture, baseUrl });
  await runRoutingProfileBrowserChecks(t, { fixture, baseUrl });
  await runLegacyControlBrowserChecks(t, { fixture, baseUrl });

  await t.test('daily model overview separates the last route, loaded default and reversible change', async st => {
    const model = (id, label, enabled = true) => ({ id, label, enabled, provider: 'fixture', protocols: ['openai-chat'], source: 'discovered' });
    const { page, state, saved } = await fixture(st, {
      configuration: {
        models: [model('model-alpha', 'Alpha'), model('fixture/beta', 'Beta'), model('paused', 'Paused', false)],
        editable: { activeModel: 'model-alpha', clientDefaults: { codex: 'model-alpha' } },
      },
      gatewayStatus: { running: true, managed: true, ready: true, configuredModelCount: 2, defaultRouteReady: true, loadedRevision: '1'.padStart(64, '0') },
      viewport: { width: 390, height: 820 },
    });
    state.recent = [{ at: '2026-12-11T16:20:00Z', modelId: 'fixture/beta', providerId: 'fixture', clientId: 'codex', status: 200 }];
    await page.goto(`${baseUrl}/routing`);
    await visible(page, page.getByText('路由状态：可路由 2 个模型', { exact: true }));
    const panel = page.getByRole('region', { name: '普通对话模型' });
    assert.equal(await panel.count(), 1, 'overview must show the current model without opening assignments');
    const button = name => page.getByRole('button', { name, exact: true });
    await visible(page, panel.getByText('Alpha', { exact: true }));
    await visible(page, panel.getByText('已加载', { exact: true }));
    await visible(page, panel.getByText('Beta', { exact: true }));
    await visible(page, panel.getByText(/Codex.*200/));
    await noPageOverflow(page);
    const dialog = page.getByRole('dialog');
    async function selectBeta() {
      await button('切换模型').click();
      assert.equal(await dialog.getByRole('radio').count(), 2);
      await dialog.getByRole('searchbox').fill('BeTA');
      assert.equal(await dialog.getByRole('radio').count(), 1);
      await dialog.getByRole('radio', { name: /Beta/ }).click();
      await noPageOverflow(page);
      await dialog.getByRole('button', { name: '确认选择' }).click();
      await visible(page, panel.getByText('待保存', { exact: true }));
      await visible(page, panel.getByText('当前加载的默认模型：Alpha', { exact: true }));
      await visible(page, panel.getByText('保存后需重启网关，新模型才会生效。', { exact: true }));
      assert.equal(await button('保存全部修改').count(), 0);
    }
    await selectBeta();
    await panel.getByRole('button', { name: '撤销切换' }).click();
    await visible(page, panel.getByText('已加载', { exact: true }));
    assert.equal(state.writes.length, 0);
    await page.setViewportSize({ width: 1440, height: 920 });
    await selectBeta();
    state.gatewayStatus.needsReload = true;
    await panel.getByRole('button', { name: '保存切换' }).click();
    await visible(page, panel.getByText('待重新加载', { exact: true }));
    await visible(page, panel.getByText('当前加载的默认模型：Alpha', { exact: true }));
    assert.equal(saved().activeModel, 'model:fixture%2Fbeta');
    assert.equal(saved().clientDefaults.codex, 'model:model-alpha');
    assert.equal(state.writes.length, 1);
    assert.deepEqual(state.gatewayActions, []);
    state.gatewayStatus.needsReload = false;
    state.gatewayStatus.loadedRevision = state.catalogHash;
    state.recent = [{ clientId: 'claude', modelId: 'model-alpha', status: 502 }];
    await visible(page, panel.getByText('已加载', { exact: true }));
    await visible(page, panel.getByText(/Claude Code.*502/));
    state.catalogHash = '9'.repeat(64);
    await visible(page, panel.getByText('配置已在别处修改', { exact: true }));
    assert.equal(await button('切换模型').count(), 0);
  });

  await t.test('local model preview reads on demand and stages one exact model only after confirmation', async st => {
    const { page, state, saved } = await fixture(st, { empty: true, viewport: { width: 390, height: 820 } });
    let reads = 0;
    await page.route('**/api/model-routing/models/local', route => {
      reads++;
      assert.equal(route.request().method(), 'GET');
      return route.fulfill(reads === 1
        ? { json: { models: [] } }
        : { json: { models: ['Demo/Alpha', 'Org/Case-Sensitive'] } });
    });
    await page.goto(`${baseUrl}/routing`);
    await visible(page, page.getByText('还没有可选模型', { exact: true }));
    const button = name => page.getByRole('button', { name, exact: true });
    const preview = button('读取本机模型');
    assert.equal(reads, 0);
    assert.equal(await preview.count(), 1, 'preview is available before saving a provider');
    await preview.click();
    const dialog = page.getByRole('dialog');
    await visible(page, dialog.getByText(/没有返回模型/));
    await dialog.getByRole('button', { name: '重试', exact: true }).click();
    const stage = dialog.getByRole('button', { name: '加入草稿并设为默认', exact: true });
    await visible(page, dialog.getByText('Demo/Alpha', { exact: true }));
    assert.equal(await stage.isDisabled(), true);
    await dialog.getByRole('button', { name: '取消', exact: true }).click();
    assert.equal(await button('保存全部修改').count(), 0);
    await preview.click();
    await dialog.getByRole('searchbox').fill('case');
    assert.equal(await dialog.getByText('Demo/Alpha', { exact: true }).count(), 0);
    await dialog.getByText('Org/Case-Sensitive', { exact: true }).click();
    await noPageOverflow(page);
    await stage.click();
    await visible(page, page.getByText('待保存的普通对话默认模型：Org/Case-Sensitive', { exact: true }));
    assert.equal(state.writes.length, 0);
    assert.equal(reads, 3);
    await button('放弃修改').click();
    await button('确认放弃修改').click();
    await preview.click();
    await dialog.getByText('Org/Case-Sensitive', { exact: true }).click();
    await stage.click();
    await button('保存全部修改').click();
    await visible(page, page.getByText('与已读取配置一致', { exact: true }));
    assert.equal(saved().providers[0].baseUrl, 'http://127.0.0.1:3425/v1');
    assert.equal(saved().providers[0].authMode, 'none');
    assert.equal(saved().customModels.length, 1);
    assert.equal(saved().customModels[0].upstreamModel, 'Org/Case-Sensitive');
    assert.equal(saved().activeModel, 'model:magpie%2Forg%2Fcase-sensitive');
    assert.deepEqual(state.gatewayActions, []);
    assert.equal(state.refreshes, 0);
  });

  await t.test('gateway journey sets a normal chat default in the provider list without saving or writing client settings', async st => {
    const model = (id, label, enabled = true) => ({ id, label, enabled, provider: 'fixture', protocols: ['openai-chat'], source: 'discovered' });
    const { page, state, saved } = await fixture(st, {
      configuration: {
        models: [model('model-alpha', 'Alpha'), model('fixture/beta', 'Beta'), model('paused', 'Paused', false)],
        editable: { activeModel: 'model-alpha', matrix: { default: { implementer: 'model-alpha' }, clients: {} } },
      },
      viewport: { width: 390, height: 900 },
    });
    await page.goto(`${baseUrl}/routing/providers`);
    const nav = page.getByRole('navigation', { name: '网关工作区' });
    const list = page.getByRole('list', { name: 'fixture 模型', exact: true });
    await visible(page, list);
    const row = label => list.getByRole('listitem').filter({ hasText: label });
    const select = row('Beta').getByRole('button', { name: /设为默认/ });
    assert.equal(await select.count(), 1, 'a routable model can be selected where it was discovered');
    assert.equal(await row('Paused').getByRole('button', { name: /设为默认/ }).count(), 0);
    await select.click();
    await visible(page, row('Beta').getByText('默认模型', { exact: true }));
    await visible(page, page.getByText('待保存的普通对话默认模型：Beta', { exact: true }));
    await page.getByRole('button', { name: '撤销默认选择', exact: true }).click();
    await visible(page, row('Alpha').getByText('默认模型', { exact: true }));
    await select.click();
    await noPageOverflow(page);
    assert.equal(state.writes.length, 0);
    await page.getByRole('button', { name: '放弃修改', exact: true }).click();
    await page.getByRole('button', { name: '确认放弃修改' }).click();
    await visible(page, row('Alpha').getByText('默认模型', { exact: true }));
    await select.click();
    await nav.getByRole('button', { name: /模型分配/ }).click();
    await visible(page, page.getByRole('heading', { name: '默认分配', exact: true }));
    assert.match(await assignmentRow(page, '普通对话').innerText(), /Beta/u);
    assert.equal(state.writes.length, 0);
    await page.getByRole('button', { name: '保存全部修改', exact: true }).click();
    await visible(page, page.getByText('与已读取配置一致', { exact: true }));
    assert.equal(saved().activeModel, 'model:fixture%2Fbeta');
    assert.equal(saved().matrix.default.implementer, 'model:model-alpha');
    assert.deepEqual(state.gatewayActions, []);
    await page.getByRole('button', { name: '检查运行与接入' }).click();
    await visible(page, page.getByRole('heading', { name: '本地网关', exact: true }));
    assert.deepEqual(state.gatewayActions, []);
  });

  await t.test('gateway draft survives sections, history, other views and ws deep links', async st => {
    const { page, state, saved } = await fixture(st);
    await page.goto(`${baseUrl}/routing/config?ws=browser-fixture`);
    await visible(page, page.getByRole('heading', { name: '默认分配', exact: true }));
    await assign(page, '实现', /Beta/);
    await visible(page, page.getByText('有未保存的修改', { exact: true }));
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /供应商与模型/ }).click();
    assert.equal(new URL(page.url()).searchParams.get('ws'), 'browser-fixture');
    assert.equal(new URL(page.url()).pathname, '/routing/providers');
    assert.equal(await page.getByRole('button', { name: '刷新模型目录', exact: true }).isDisabled(), true);
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /请求记录/ }).click();
    await visible(page, page.getByRole('heading', { name: '请求明细' }));
    await page.goBack();
    await visible(page, page.getByRole('heading', { name: '上游供应商' }));
    await page.goBack();
    await visible(page, assignmentRow(page, '实现'));
    assert.match(await assignmentRow(page, '实现').innerText(), /Beta/);
    await page.goForward();
    await visible(page, page.getByRole('heading', { name: '上游供应商' }));
    await page.getByRole('navigation', { name: '主导航' }).getByRole('button', { name: 'Agent 客户端', exact: true }).click();
    await page.getByRole('navigation', { name: '主导航' }).getByRole('button', { name: '模型路由', exact: true }).click();
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /模型分配/ }).click();
    assert.match(await assignmentRow(page, '实现').innerText(), /Beta/);
    assert.equal(state.writes.length, 0, 'tab changes must not write configuration');
    await page.getByRole('button', { name: '保存全部修改', exact: true }).click();
    await visible(page, page.getByText('配置已保存，写入前已自动备份。', { exact: true }));
    assert.equal(saved().matrix.default.implementer, 'model:model-beta');
    await page.reload();
    assert.match(await assignmentRow(page, '实现').innerText(), /Beta/);
    assert.equal(new URL(page.url()).searchParams.get('ws'), 'browser-fixture');
    // Empty values must round-trip through Radix without exposing its internal sentinel.
    await assign(page, '实现', 'inherit');
    await assign(page, '实现', /Beta/, 'claude');
    await assign(page, '实现', 'inherit', 'claude');
    await page.getByRole('button', { name: '保存全部修改', exact: true }).click();
    await visible(page, page.getByText('与已读取配置一致', { exact: true }));
    assert.equal(saved().matrix.default.implementer, undefined);
    assert.equal(saved().matrix.clients.claude.implementer, undefined);
    assert.doesNotMatch(JSON.stringify(state.writes), /__rex_empty_option__/);
  });

  await t.test('failed saves and 409 retain the draft; reload and discard require confirmation', async st => {
    const { page, state } = await fixture(st);
    await page.goto(`${baseUrl}/routing/config`);
    await assign(page, '实现', /Beta/);
    for (const status of [503, 409]) {
      state.failSave = status;
      await page.getByRole('button', { name: '保存全部修改', exact: true }).click();
      await visible(page, page.getByText(status === 409 ? /配置已被其他窗口或 CLI 修改/ : 'fixture save unavailable', { exact: status !== 409 }));
      assert.match(await assignmentRow(page, '实现').innerText(), /Beta/);
      await visible(page, page.getByText('有未保存的修改', { exact: true }));
    }
    await page.getByRole('button', { name: '重新读取配置', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '继续编辑' }).click();
    assert.match(await assignmentRow(page, '实现').innerText(), /Beta/);
    state.failRead = true;
    await page.getByRole('button', { name: '重新读取配置', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '确认重新读取' }).click();
    await visible(page, page.getByText(/配置快照未能更新，当前草稿已保留/));
    assert.match(await assignmentRow(page, '实现').innerText(), /Beta/);
    state.failRead = false;
    await page.getByRole('button', { name: '放弃修改', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '确认放弃修改' }).click();
    assert.match(await assignmentRow(page, '实现').innerText(), /fixture \/ Alpha/);
    assert.equal(state.writes.length, 2);
  });

  await t.test('providers and custom models stage changes; discovery has dirty and confirmation gates', async st => {
    const { page, state, saved } = await fixture(st);
    await page.goto(`${baseUrl}/routing?section=providers`);
    await page.getByRole('button', { name: '添加供应商', exact: true }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('textbox', { name: '供应商标识', exact: true }).fill('my-upstream');
    await dialog.getByRole('textbox', { name: 'API 端点', exact: true }).fill('ftp://example.invalid');
    await dialog.getByRole('button', { name: '加入草稿' }).click();
    await visible(page, dialog.getByText(/HTTP\(S\)/));
    await dialog.getByRole('textbox', { name: 'API 端点', exact: true }).fill('https://example.invalid/v1');
    await dialog.getByRole('button', { name: 'API 密钥来源：环境变量引用', exact: true }).click();
    await dialog.getByRole('textbox', { name: '密钥环境变量引用', exact: true }).fill('not-an-env-reference');
    await dialog.getByRole('button', { name: '加入草稿' }).click();
    await visible(page, dialog.getByText(/不能填写真实密钥/));
    await dialog.getByRole('textbox', { name: '密钥环境变量引用', exact: true }).fill('env:MY_FIXTURE_KEY');
    await dialog.getByRole('button', { name: '加入草稿' }).click();
    await visible(page, page.getByRole('button', { name: '编辑供应商 my-upstream' }));
    await page.getByRole('button', { name: '手动添加', exact: true }).click();
    await dialog.getByRole('textbox', { name: '真实上游模型 ID', exact: true }).fill('My-Real-Model');
    await dialog.getByRole('textbox', { name: '模型标识', exact: true }).fill('my-custom');
    await dialog.getByRole('textbox', { name: '模型显示名称', exact: true }).fill('My Custom');
    assert.equal(await dialog.getByRole('textbox', { name: '所属供应商', exact: true }).inputValue(), 'my-upstream');
    await dialog.getByRole('button', { name: '加入草稿' }).click();
    assert.equal(state.writes.length, 0);
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /模型分配/ }).click();
    await assign(page, '实现', /My Custom/);
    await page.getByRole('button', { name: '保存全部修改', exact: true }).click();
    await visible(page, page.getByText('与已读取配置一致', { exact: true }));
    assert.equal(saved().matrix.default.implementer, 'model:my-custom');
    assert.equal(saved().customModels[0].provider, 'my-upstream');
    assert.equal(saved().customModels[0].upstreamModel, 'My-Real-Model');
    assert.equal(saved().providers.find(provider => provider.id === 'my-upstream').endpointStyle, 'standard');
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /供应商与模型/ }).click();
    await page.getByRole('button', { name: '编辑供应商 my-upstream' }).click();
    await dialog.getByRole('textbox', { name: 'API 端点', exact: true }).fill('https://example.invalid/updated');
    await dialog.getByRole('checkbox', { name: '我确认这些账号密钥可以用于新的 API 端点' }).check();
    await dialog.getByRole('button', { name: '加入草稿' }).click();
    assert.equal(await page.getByRole('button', { name: '刷新模型目录', exact: true }).isDisabled(), true);
    await page.getByRole('button', { name: '放弃修改', exact: true }).click();
    await dialog.getByRole('button', { name: '确认放弃修改' }).click();
    await page.getByRole('button', { name: '刷新模型目录', exact: true }).click();
    await dialog.getByRole('button', { name: '取消', exact: true }).click();
    assert.equal(state.refreshes, 0);
    await page.getByRole('button', { name: '刷新模型目录', exact: true }).click();
    state.refreshFailures = [{ provider: 'fixture', errors: [{ protocol: 'claude', error: 'fixture network failure' }] }];
    await dialog.getByRole('button', { name: '确认刷新', exact: true }).click();
    await visible(page, page.getByText(/发现 2 个模型/));
    await visible(page, page.getByText(/部分来源读取失败：fixture \/ claude；已有目录已保留/));
    assert.equal(state.refreshes, 1);
    await page.getByRole('textbox', { name: '搜索模型目录' }).fill('My Custom');
    assert.equal(await page.getByRole('list', { name: 'my-upstream 模型', exact: true }).getByRole('listitem').count(), 1);
  });

  await t.test('empty access is truthful at desktop and 390px; explicit local setup stays separate from runtime', async st => {
    const { page, state, saved } = await fixture(st, { empty: true, viewport: { width: 390, height: 900 }, reducedMotion: 'reduce' });
    const artifacts = process.env.AIOS_GATEWAY_TEST_ARTIFACTS;
    if (artifacts) fs.mkdirSync(artifacts, { recursive: true });
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 900 });
      await page.goto(`${baseUrl}/routing`);
      // The compact overview states model access via the runtime-ready badge + one-line summary;
      // the old "尚未配置模型访问" heading panel was removed to shorten the page.
      await visible(page, page.getByText('路由状态：监听已启动，但尚无模型访问配置', { exact: true }));
      await visible(page, page.getByRole('list', { name: '接入步骤' }).getByText('配置模型来源', { exact: true }));
      const codex = page.getByRole('combobox', { name: 'Codex 接入模型' });
      assert.equal(await codex.innerText(), '未接入');
      assert.equal(await codex.isDisabled(), true);
      await noPageOverflow(page);
      if (artifacts) await page.screenshot({ path: path.join(artifacts, `gateway-empty-overview-${width}.png`), fullPage: true });
      await page.getByRole('button', { name: '配置模型来源', exact: true }).click();
      await visible(page, page.getByText('添加第一个模型来源', { exact: true }));
      assert.equal(state.gatewayActions.length, 0);
      await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /模型分配/ }).click();
      await visible(page, page.getByRole('heading', { name: '尚无可路由模型', exact: true }));
      assert.equal(await assignmentRow(page, '实现').getByRole('button', { name: '修改', exact: true }).isDisabled(), true);
      await noPageOverflow(page);
      if (artifacts) await page.screenshot({ path: path.join(artifacts, `gateway-empty-policy-${width}.png`), fullPage: true });
    }
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /供应商与模型/ }).click();
    await visible(page, page.getByText('添加第一个模型来源', { exact: true }));
    assert.equal(await page.getByRole('button', { name: '刷新模型目录', exact: true }).isDisabled(), true);
    await page.getByRole('button', { name: '添加供应商', exact: true }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('textbox', { name: '供应商标识', exact: true }).fill('local');
    await dialog.getByRole('textbox', { name: 'API 端点', exact: true }).fill('http://127.0.0.1:19001/v1');
    await choose(page, '供应商认证方式', /无需认证/);
    await dialog.getByRole('button', { name: '加入草稿', exact: true }).click();
    await page.getByRole('button', { name: '手动添加', exact: true }).click();
    await dialog.getByRole('textbox', { name: '真实上游模型 ID', exact: true }).fill('Org/Model-Instruct');
    await dialog.getByRole('button', { name: '加入草稿', exact: true }).click();
    assert.equal(state.writes.length, 0);
    await page.getByRole('button', { name: '保存全部修改', exact: true }).click();
    await visible(page, page.getByText('与已读取配置一致', { exact: true }));
    assert.equal(saved().providers[0].authMode, 'none');
    assert.equal(saved().providers[0].endpointStyle, 'standard');
    assert.equal(saved().customModels[0].upstreamModel, 'Org/Model-Instruct');
    assert.equal(saved().customModels[0].provider, 'local');
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /运行总览/ }).click();
    await visible(page, page.getByText('路由状态：监听已启动，但尚无模型访问配置', { exact: true }));
    assert.equal(state.gatewayActions.length, 0, 'saved models must not imply a restarted or connected runtime');
    assert.equal(state.refreshes, 0, 'manual setup must not make an implicit discovery request');
    await noPageOverflow(page);
    assert.equal(await page.evaluate(() => document.getAnimations().filter(animation => animation.playState === 'running').length), 0);
  });

  await t.test('gateway guide navigates to the blocking step without choosing a client', async st => {
    const { page, state } = await fixture(st, {
      gatewayStatus: { running: true, ready: true, managed: true, pid: 123, configuredModelCount: 2, defaultRouteReady: false },
      connectionOverrides: { claude: { connected: false } },
    });
    const button = name => page.getByRole('button', { name, exact: true });
    const overview = async () => page.goto(`${baseUrl}/routing`);
    await overview();
    await button('设置默认模型').click();
    await visible(page, page.getByRole('heading', { name: '默认分配', exact: true }));
    state.gatewayStatus.defaultRouteReady = true;
    await overview();
    await button('接入第一个客户端').click();
    assert.equal(await page.getByRole('dialog').count(), 0);
    const picker = page.getByRole('combobox', { name: 'Codex 接入模型' });
    await pickAgentModel(page, 'Codex', /Alpha/u);
    await page.getByRole('dialog').getByRole('button', { name: '取消', exact: true }).click();
    assert.equal(await picker.innerText(), '选择模型接入');
    state.gatewayStatus.needsReload = true;
    await overview();
    await button('重启并加载配置').click();
    await page.getByRole('dialog').getByRole('button', { name: '取消', exact: true }).click();
    assert.equal(await picker.isDisabled(), true);
    assert.deepEqual(state.gatewayActions, []);
    await button('重启并加载配置').click();
    await button('确认重启').click();
    await visible(page, page.getByText('已重新启动，加载结果见运行状态。', { exact: true }));
    assert.deepEqual(state.gatewayActions, [{ action: 'stop', confirm: true }, { action: 'start', confirm: true, port: 3127 }]);
  });

  await t.test('runtime control is confirmed and separate from traffic; request filters preserve totals', async st => {
    const { page, state } = await fixture(st);
    await page.goto(`${baseUrl}/routing`);
    await visible(page, page.getByText('有客户端仍指向网关。', { exact: false }));
    await page.getByText('手动接入（隔离模式，不碰真实配置）', { exact: true }).click();
    await visible(page, page.getByText('aios model-router connect --isolated --port 3127', { exact: true }));
    assert.equal(await page.getByRole('combobox', { name: 'Codex 接入模型' }).isDisabled(), true);
    await page.getByRole('button', { name: '启动网关', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '取消', exact: true }).click();
    assert.equal(state.gatewayActions.length, 0);
    await page.getByRole('button', { name: '启动网关', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '确认启动', exact: true }).click();
    await visible(page, page.getByRole('button', { name: '关闭网关', exact: true }));
    assert.deepEqual(state.gatewayActions, [{ action: 'start', confirm: true, port: 3127 }]);
    const approvedRevision = state.catalogHash;
    await pickAgentModel(page, 'Codex', /AIOS Auto/u);
    await visible(page, page.getByRole('dialog').getByText(/http:\/\/127\.0\.0\.1:3127/));
    await Promise.all([
      page.waitForResponse(response => response.url().endsWith('/api/model-routing/gateway') && response.request().method() === 'GET'),
      page.getByRole('dialog').getByRole('button', { name: '确认接入', exact: true }).click(),
    ]);
    assert.deepEqual(state.gatewayActions[1], { action: 'connect', confirm: true, client: 'codex', port: 3127, expectedRevision: approvedRevision, target: 'auto' });
    await page.getByRole('navigation', { name: '网关工作区' }).getByRole('button', { name: /请求记录/ }).click();
    await visible(page, page.getByRole('heading', { name: '请求明细' }));
    await choose(page, '筛选请求结果', '仅失败');
    assert.equal(await page.locator('tbody tr:visible').count(), 1);
    await page.getByRole('button', { name: '查看请求 1' }).click();
    await visible(page, page.getByRole('dialog').getByText('fixture upstream unavailable'));
    assert.equal(await page.getByRole('dialog').getByText('未记录', { exact: true }).count(), 2, 'missing token data must not become zero');
    await page.keyboard.press('Escape');
    await choose(page, '筛选请求结果', '全部结果');
    await page.getByRole('textbox', { name: '搜索请求' }).fill('model-alpha');
    assert.equal(await page.locator('tbody tr:visible').count(), 2);
    const before = state.gatewayReads;
    // Cross one gateway poll interval while its section is inactive.
    await page.waitForTimeout(2800);
    assert.equal(state.gatewayReads, before);
    assert.match(await page.locator('main').innerText(), /日志内请求\s+3/);
    await page.getByRole('textbox', { name: '搜索请求' }).fill('');
    await page.getByRole('button', { name: '查看请求 2' }).focus();
    await page.evaluate(() => { window.__focusedRequest = document.activeElement; });
    state.recent.unshift({ recordKey: 'fixture-4', at: '2026-11-15T08:00:01Z', clientId: 'pi', modelId: 'model-beta', status: 200 });
    await page.waitForResponse(response => response.url().includes('/api/model-routing/decisions?limit=100'));
    await page.getByRole('button', { name: '查看请求 4' }).waitFor();
    assert.equal(await page.evaluate(() => window.__focusedRequest === document.activeElement && document.activeElement?.isConnected), true, 'newest-first polling must keep keyboard focus on the same request');
  });

  await t.test('short mobile dirty save bar keeps all actions reachable and confirmations safe', async st => {
    const { page, state, saved } = await fixture(st, { viewport: { width: 390, height: 640 }, reducedMotion: 'reduce' });
    await page.goto(`${baseUrl}/routing/config`);
    await assign(page, '实现', /Beta/);
    await chooseTheme(page, 'dark');
    await visible(page, page.getByText('有未保存的修改', { exact: true }));
    for (const name of ['重新读取配置', '放弃修改', '保存全部修改']) {
      const button = page.getByRole('button', { name, exact: true });
      const box = await button.boundingBox();
      assert.ok(box && box.x >= 0 && box.y >= 0 && box.x + box.width <= 391 && box.y + box.height <= 641, `${name} must remain inside the short mobile viewport`);
      await button.click({ trial: true });
    }
    await noPageOverflow(page);
    const artifacts = process.env.AIOS_GATEWAY_TEST_ARTIFACTS;
    if (artifacts) {
      fs.mkdirSync(artifacts, { recursive: true });
      await page.screenshot({ path: path.join(artifacts, 'gateway-dirty-save-bar-390x640.png') });
    }
    await page.getByRole('button', { name: '重新读取配置', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '继续编辑', exact: true }).click();
    assert.match(await assignmentRow(page, '实现').innerText(), /Beta/);
    await page.getByRole('button', { name: '放弃修改', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '确认放弃修改', exact: true }).click();
    assert.match(await assignmentRow(page, '实现').innerText(), /fixture \/ Alpha/);
    await assign(page, '实现', /Beta/);
    await page.getByRole('button', { name: '重新读取配置', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name: '确认重新读取', exact: true }).click();
    await visible(page, page.getByText('与已读取配置一致', { exact: true }));
    assert.equal(state.writes.length, 0, 'discard and reload must not save');
    await assign(page, '实现', /Beta/);
    await page.getByRole('button', { name: '保存全部修改', exact: true }).click();
    await visible(page, page.getByText('与已读取配置一致', { exact: true }));
    assert.equal(saved().matrix.default.implementer, 'model:model-beta');
    assert.equal(state.writes.length, 1);
  });

  await t.test('desktop, 390px dark and reduced-motion layouts have no document overflow', async st => {
    const { page } = await fixture(st);
    const artifacts = process.env.AIOS_GATEWAY_TEST_ARTIFACTS;
    if (artifacts) fs.mkdirSync(artifacts, { recursive: true });
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 1000 });
      await page.emulateMedia({ reducedMotion: width === 390 ? 'reduce' : 'no-preference' });
      for (const section of ['overview', 'providers', 'policy', 'requests']) {
        await page.goto(`${baseUrl}${section === 'policy' ? '/routing/config' : `/routing?section=${section}`}`);
        const ready = section === 'overview' ? '本地网关' : section === 'providers' ? '上游供应商' : section === 'policy' ? '默认分配' : '请求明细';
        await visible(page, page.getByRole('heading', { name: ready, exact: true }));
        await chooseTheme(page, width === 390 ? 'dark' : 'light');
        await visible(page, page.getByRole('heading', { name: ready, exact: true }));
        if (artifacts) {
          await page.screenshot({ path: path.join(artifacts, `gateway-${section}-${width}.png`), fullPage: true });
          if (width === 390) await page.screenshot({ path: path.join(artifacts, `gateway-${section}-${width}-viewport.png`) });
        }
        await noPageOverflow(page);
        if (section === 'providers' && width === 390) {
          await page.getByRole('button', { name: '编辑供应商 fixture', exact: true }).click();
          const dialog = page.getByRole('dialog');
          const box = await dialog.boundingBox();
          assert.ok(box.x >= 0 && box.y >= 0 && box.x + box.width <= width + 1 && box.y + box.height <= 1001, 'provider form must fit the mobile viewport');
          if (artifacts) await page.screenshot({ path: path.join(artifacts, 'gateway-provider-dialog-390.png') });
          await dialog.getByRole('button', { name: '取消', exact: true }).click();
          await noPageOverflow(page);
        }
        if (section === 'policy') {
          await assignmentRow(page, '实现').getByRole('button', { name: '修改', exact: true }).click();
          await page.getByRole('dialog').getByRole('radio', { name: '指定模型', exact: true }).check();
          await page.getByRole('combobox', { name: '指定模型', exact: true }).click();
          const box = await page.getByRole('listbox').boundingBox();
          assert.ok(box.x >= 0 && box.x + box.width <= width + 1, 'model menu must fit the viewport');
          await page.keyboard.press('Escape');
          await page.keyboard.press('Escape');
        }
      }
      if (width === 390) {
        const animated = await page.evaluate(() => document.getAnimations().filter(animation => animation.playState === 'running').length);
        assert.equal(animated, 0, 'reduced motion must not leave running animations');
      }
    }
    await page.goto(`${baseUrl}/gateway?ws=browser-fixture`);
    if (new URL(page.url()).pathname !== '/routing') {
      await page.waitForURL(url => new URL(url).pathname === '/routing', { timeout: 30_000 });
    }
    assert.equal(new URL(page.url()).pathname, '/routing');
    assert.equal(new URL(page.url()).searchParams.get('ws'), 'browser-fixture');
    await page.setViewportSize({ width: 1440, height: 1000 });
    for (const pathname of ['/routing', '/routing?section=providers', '/routing/config', '/routing?section=requests']) {
      await page.goto(`${baseUrl}${pathname}`);
      await chooseTheme(page, 'light');
      await page.evaluate(() => { document.documentElement.style.fontSize = '200%'; });
      await visible(page, page.getByRole('navigation', { name: '网关工作区' }));
      await noPageOverflow(page);
    }
  });
}
