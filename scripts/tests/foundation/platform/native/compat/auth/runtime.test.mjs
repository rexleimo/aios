import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { binary, cleanup, connect, text } from '../../mcp-client.mjs';

function isolated(t) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-auth-runtime-'));
  cleanup(t, () => fs.rmSync(directory, { recursive: true, force: true }));
  const env = { ...process.env, PATH: path.join(directory, 'no-backend-runtimes'),
    HOME: directory, USERPROFILE: directory, AIOS_HOME: directory, TEMP: directory, TMP: directory,
    BROWSER_USE_CDP_URL: 'http://127.0.0.1:1', HTTP_PROXY: '', HTTPS_PROXY: '', ALL_PROXY: '',
    http_proxy: '', https_proxy: '', all_proxy: '' };
  for (const key of Object.keys(env)) if (key.startsWith('AIOS_CRED_')) delete env[key];
  return { cwd: directory, env };
}

test('root artifact declares complete Auth and credential routes alongside existing services', t => {
  const result = spawnSync(binary, ['capabilities'], { ...isolated(t), encoding: 'utf8', windowsHide: true, timeout: 5000 });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0);
  assert.equal(result.stderr, '');
  const capabilities = JSON.parse(result.stdout);
  assert.equal(capabilities.schemaVersion, 1);
  assert.equal(capabilities.runtime, 'aios-native');
  for (const service of ['auth', 'memory', 'shell']) assert.ok(capabilities.services.includes(service));
  for (const command of ['auth', 'cred', 'contextdb', 'cli', 'rex-api']) assert.ok(capabilities.commands.includes(command));
});

test('root Auth process preserves exact frozen protocol, tools and configure without other runtimes', async t => {
  const oracle = JSON.parse(fs.readFileSync(new URL('./fixtures/legacy.json', import.meta.url), 'utf8'));
  const session = connect(t, { args: ['auth'], ...isolated(t) });
  assert.deepEqual((await session.request(1, 'initialize', { protocolVersion: 'ignored' })).result, oracle.initialize);
  assert.deepEqual((await session.request(2, 'tools/list')).result.tools, oracle.tools);
  assert.equal(text(await session.request(3, 'tools/call', {
    name: 'browser_configure_credentials', arguments: { site: 'xiaohongshu' },
  })), oracle.configure);
  assert.equal(session.child.stdin.writableEnded, false);
  assert.deepEqual((await session.request(4, 'tools/call', { name: 'browser_login', arguments: null })).error,
    { code: -32602, message: 'Invalid tool arguments' });
  await session.close();
  assert.equal(await session.closed, 0);
  assert.equal(session.stderr, '');
});

if (process.platform === 'linux') {
  test('production Auth reports honest unsupported-platform errors and stays usable', async t => {
    const session = connect(t, { args: ['auth'], ...isolated(t) });
    let id = 1;
    for (const name of ['browser_login', 'browser_check_auth']) {
      const response = await session.request(id++, 'tools/call', { name, arguments: { site: 'jimeng' } });
      assert.equal(response.result.isError, undefined);
      assert.deepEqual(JSON.parse(text(response)), { status: 'error', message: 'macOS Keychain is unavailable on this platform.' });
    }
    assert.equal((await session.request(id, 'tools/list')).result.tools.length, 3);
    await session.close();
    assert.equal(await session.closed, 0);
  });

  test('all five production cred routes return exact truthful errors without success output', t => {
    const options = { ...isolated(t), encoding: 'utf8', windowsHide: true, timeout: 5000 };
    for (const args of [['set', 'jimeng', '', 'synthetic-input'], ['get', 'jimeng'], ['list'],
      ['delete', 'jimeng'], ['set-username', 'jimeng', 'synthetic-user']]) {
      const result = spawnSync(binary, ['cred', ...args], options);
      assert.equal(result.error, undefined);
      assert.equal(result.status, 1, args[0]);
      assert.equal(result.stdout, '', args[0]);
      assert.equal(result.stderr, 'error: macOS Keychain is unavailable on this platform.\n', args[0]);
    }
    const result = spawnSync(binary, ['cred', 'set'], options);
    assert.equal(result.status, 1);
    assert.equal(result.stdout, '');
    assert.equal(result.stderr, 'error: Usage: aios cred set <site> <account> <password>\n');
  });
}

if (process.platform === 'win32') {
  test('production Auth uses Windows Credential Manager and reports honest missing-credential state', async t => {
    const session = connect(t, { args: ['auth'], ...isolated(t) });
    const missingAccount = `aios-runtime-missing-${process.pid}`;
    const loginRes = await session.request(1, 'tools/call', { name: 'browser_login', arguments: { site: 'jimeng', account: missingAccount } });
    assert.equal(loginRes.result.isError, undefined);
    assert.deepEqual(JSON.parse(text(loginRes)), {
      status: 'reauth_required',
      auth_state_class: 'login_required',
      requireHumanReauth: true,
      message: `No credentials for jimeng/${missingAccount}. Use browser_configure_credentials or log in manually.`,
      has_username: false,
      username: null,
    });
    const checkRes = await session.request(2, 'tools/call', { name: 'browser_check_auth', arguments: { site: 'jimeng', account: missingAccount } });
    assert.equal(checkRes.result.isError, undefined);
    assert.deepEqual(JSON.parse(text(checkRes)), {
      site: 'jimeng',
      auth_state_class: 'unknown',
      has_credentials_configured: false,
      username: null,
      login_url: 'https://jimeng.jianying.com/ai-tool/user/login',
    });
    assert.equal((await session.request(3, 'tools/list')).result.tools.length, 3);
    await session.close();
    assert.equal(await session.closed, 0);
  });

  test('production cred routes complete a Windows Credential Manager roundtrip and clean up', t => {
    const options = { ...isolated(t), encoding: 'utf8', windowsHide: true, timeout: 5000 };
    const account = `aios-runtime-test-${process.pid}`;
    t.after(() => {
      spawnSync(binary, ['cred', 'delete', 'jimeng', account], options);
    });

    const setRes = spawnSync(binary, ['cred', 'set', 'jimeng', account, 'synthetic-pass'], options);
    assert.equal(setRes.error, undefined);
    assert.equal(setRes.status, 0);
    assert.equal(setRes.stdout, 'ok\n');
    assert.equal(setRes.stderr, '');

    const getRes = spawnSync(binary, ['cred', 'get', 'jimeng', account], options);
    assert.equal(getRes.status, 0);
    assert.equal(getRes.stdout, 'synthetic-pass\n');
    assert.equal(getRes.stderr, '');

    const listRes = spawnSync(binary, ['cred', 'list'], options);
    assert.equal(listRes.status, 0);
    assert.equal(listRes.stderr, '');
    assert.ok(Array.isArray(JSON.parse(listRes.stdout)));

    const delRes = spawnSync(binary, ['cred', 'delete', 'jimeng', account], options);
    assert.equal(delRes.status, 0);
    assert.equal(delRes.stdout, 'deleted\n');
    assert.equal(delRes.stderr, '');

    const missingRes = spawnSync(binary, ['cred', 'get', 'jimeng', account], options);
    assert.equal(missingRes.status, 1);
    assert.equal(missingRes.stdout, '');
    assert.equal(missingRes.stderr, 'error: credential not found\n');

    const badUserSite = spawnSync(binary, ['cred', 'set-username', 'unsupported-site', 'synthetic-user'], options);
    assert.equal(badUserSite.status, 1);
    assert.match(badUserSite.stderr, /Unsupported site: unsupported-site/);

    const usageRes = spawnSync(binary, ['cred', 'set'], options);
    assert.equal(usageRes.status, 1);
    assert.equal(usageRes.stdout, '');
    assert.equal(usageRes.stderr, 'error: Usage: aios cred set <site> <account> <password>\n');
  });
}
