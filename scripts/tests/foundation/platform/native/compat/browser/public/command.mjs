import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { Channel } from '../fixtures/channel.mjs';
import { descendants } from '../fixtures/owned.mjs';

export const caseID = 'BR-PUB-001';

export async function assertPublicBrowser(context) {
  const { root, owned, binary, runtimeVersion, workspace, env, testRoot } = context;
  const child = await owned.spawn(binary, ['browser'], { cwd: workspace, env });
  let stderr = Buffer.concat(child.browserTestCapture?.stderr ?? []).toString('utf8');
  child.stderr.setEncoding('utf8');
  child.stderr.on('data', chunk => { stderr += chunk; });
  const channel = new Channel(child);
  owned.own(channel);
  context.observation = { caseID, publicEntry: [binary, 'browser'], trace: channel.trace };
  try {
    await channel.initialize();
    const tools = await channel.request('tools', 'tools/list', {});
    const expected = JSON.parse(await fs.readFile(path.join(testRoot, 'expect/tools.json'), 'utf8'));
    assert.deepEqual(tools, { jsonrpc: '2.0', id: 'tools', result: { tools: expected } });
    const health = await channel.tool('health', 'browser_health');
    assert.equal(health.isError, undefined);
    assert.deepEqual(health.value, {
      ok: true, browserReady: false,
      server: { name: 'aios-browser-mcp', version: '1.0.0' },
      runtime: { nodeVersion: runtimeVersion, platform: process.platform, workspaceRoot: workspace },
      profiles: [],
      recommendations: ['No configured profiles; browser_launch will use the default local profile.'],
    });
    const tabs = await channel.tool('tabs', 'browser_list_tabs');
    assert.deepEqual(tabs.value, { tabs: [], profile: 'default' });
    const row = owned.children.find(item => item.child === child);
    assert.ok(row.original, 'live public service process creation identity');
    const children = await descendants(row.original);
    assert.deepEqual(children, [], 'health/list did not launch browser or worker');
    const profileEntries = await fs.readdir(env.AIOS_BROWSER_PROFILE_ROOT).catch(error => {
      if (error.code === 'ENOENT') return [];
      throw error;
    });
    assert.deepEqual(profileEntries, [], 'health did not create a browser profile');
    context.observation.result = health.value;
    context.observation.browserChildren = children;
    context.observation.status = 'PASS';
  } catch (error) {
    context.observation.status = 'FAIL';
    context.observation.actualExit = channel.exit;
    context.observation.stderr = stderr;
    context.observation.error = { name: error.name, code: error.code, message: error.message };
    throw error;
  } finally {
    context.observation.stderr = stderr;
    await channel.close();
    context.observation.joined = true;
  }
  void root;
}
