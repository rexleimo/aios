import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { createRequire } from 'node:module';
import { once } from 'node:events';
import { installedChromium } from './browser.mjs';
import { descendants, identity, sameIdentity } from './owned.mjs';

// Fixture owns this external Chromium; product borrows its CDP connection.
export async function ownChrome(context) {
  const executable = await installedChromium(context);
  const directory = path.join(context.owned.directory, `chrome-fixture-${context.owned.children.length}`);
  await fs.mkdir(directory);
  const argv = ['--headless', '--remote-debugging-port=0', '--remote-debugging-address=127.0.0.1',
    `--user-data-dir=${directory}`, '--no-first-run', '--no-default-browser-check', '--no-sandbox', '--site-per-process', 'about:blank'];
  const child = await context.owned.spawn(executable, argv, { cwd: directory, env: process.env });
  child.stdout.resume(); child.stderr.setEncoding('utf8');
  let stderr = Buffer.concat(child.browserTestCapture?.stderr ?? []).toString('utf8');
  const endpoint = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('owned Chrome endpoint not advertised within10s')), 10000);
    child.stderr.on('data', text => {
      stderr += text;
      const match = stderr.match(/DevTools listening on (ws:\/\/[^\s]+)/);
      if (match) { clearTimeout(timer); resolve(match[1]); }
    });
    const existing = stderr.match(/DevTools listening on (ws:\/\/[^\s]+)/);
    if (existing) { clearTimeout(timer); resolve(existing[1]); }
    child.once('exit', code => { clearTimeout(timer); reject(new Error(`owned fixture Chrome exited ${code}`)); });
  });
  assert.equal(new URL(endpoint).hostname, '127.0.0.1');
  const require = createRequire(path.join(context.root, 'mcp-server/package.json'));
  const WebSocket = require('ws');
  const socket = new WebSocket(endpoint);
  await once(socket, 'open');
  const pending = new Map();
  let next = 0;
  socket.on('message', bytes => {
    const frame = JSON.parse(bytes);
    if (pending.has(frame.id)) { pending.get(frame.id)(frame); pending.delete(frame.id); }
  });
  function command(method) {
    const id = ++next;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => { pending.delete(id); reject(new Error(`fixture CDP ${method} timeout`)); }, 5000);
      pending.set(id, frame => { clearTimeout(timer); resolve(frame); });
      socket.send(JSON.stringify({ id, method, params: {} }));
    });
  }
  const owner = context.owned.children.find(row => row.child === child);
  const resource = {
    endpoint, owner, directory, command,
    async assertAlive() { assert.equal(sameIdentity(owner.original, await identity(child.pid)), true, 'borrowed browser was killed'); },
    async close() {
      if (owner.joined) return;
      assert.equal(sameIdentity(owner.original, await identity(child.pid)), true, 'never close an unidentified/reused Chrome PID');
      const tracked = await descendants(owner.original);
      try { await command('Browser.close'); } catch {}
      let timer;
      try { await Promise.race([owner.closed, new Promise((_, reject) => {
        timer = setTimeout(() => reject(new Error('owned fixture Chrome not joined after Browser.close')), 10000);
      })]); } finally { clearTimeout(timer); socket.close(); }
      for (const prior of tracked) assert.equal(sameIdentity(prior, await identity(prior.pid)), false, `owned Chrome descendant survived: ${prior.pid}`);
      assert.equal(sameIdentity(owner.original, await identity(child.pid)), false);
      return { pid: owner.pid, identity: owner.original, descendants: tracked, joined: true };
    },
  };
  context.owned.own(resource);
  return resource;
}
