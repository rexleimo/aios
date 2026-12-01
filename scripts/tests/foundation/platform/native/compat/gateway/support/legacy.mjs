import assert from 'node:assert/strict';
import childProcess from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { registerHooks, syncBuiltinESMExports } from 'node:module';
import { pathToFileURL } from 'node:url';
import { sha } from './bindings.mjs';

export async function factories() {
  assert(process.env.AIOS_GATEWAY_FACTORY_CONTEXT, 'INFRA: actual SDK bridge/factory cohort not yet admitted; never count as public RED');
  const context = JSON.parse(fs.readFileSync(process.env.AIOS_GATEWAY_FACTORY_CONTEXT));
  assert.equal(sha(fs.readFileSync(context.binary)), context.binarySha256);
  assert(context.adapterRoot && context.sourceBindings && context.moduleBindings, 'INFRA: source-built isolated installation context required');
  for (const binding of [...context.sourceBindings, ...context.moduleBindings]) assert.equal(sha(fs.readFileSync(path.join(context.adapterRoot, binding.path))), binding.sha256, 'INFRA: copied actual source changed');
  const spawned = [];
  const original = childProcess.spawn;
  const originalSync = childProcess.spawnSync;
  childProcess.spawn = function (command, args, options) {
    const child = original.call(this, command, args, options);
    const entry = { child, pid: child.pid, command, args, joined: false, startedAt: new Date().toISOString() };
    child.once('close', () => { entry.joined = true; }); spawned.push(entry); return child;
  };
  syncBuiltinESMExports();
  childProcess.spawnSync = function (command, args, options) {
    const result = originalSync.call(this, command, args, options);
    spawned.push({ pid: result.pid, command, args, joined: true, sync: true, status: result.status }); return result;
  };
  syncBuiltinESMExports();
  const allowed = ['gateway/compatibility/proxy.mjs', 'gateway/app.mjs', 'gateway/serve.mjs'];
  const base = pathToFileURL(path.join(context.adapterRoot, 'scripts/lib/tooling/model-router/')).href;
  const loads = [];
  const hooks = registerHooks({ load(url, options, next) {
    if (url.startsWith(base)) {
      const relative = url.slice(base.length); loads.push(relative);
      assert(allowed.includes(relative), 'AIOS Node model business module executed: ' + relative);
    }
    return next(url, options);
  } });
  const load = relative => import(pathToFileURL(path.join(context.adapterRoot, 'scripts/lib/tooling/model-router', relative)).href);
  const proxy = await load(allowed[0]);
  return {
    ...proxy, load, context, spawned, loads,
    requireNative() { assert(spawned.some(item => path.resolve(item.command) === path.resolve(context.binary)), 'Actual Go SDK process must execute'); },
    async close() {
      childProcess.spawn = original; childProcess.spawnSync = originalSync; syncBuiltinESMExports(); hooks.deregister();
      for (const entry of spawned) {
        if (!entry.joined && entry.child.exitCode === null && entry.child.signalCode === null && entry.child.pid === entry.pid) entry.child.kill('SIGKILL');
        if (!entry.joined) await new Promise(resolve => entry.child.once('close', resolve));
        assert(entry.joined, 'Unjoined factory bridge child');
      }
    }
  };
}
export function registry(protocol = 'claude') {
  return { models: { only: { source: 'custom', provider: 'local', upstreamModel: 'vendor-model', protocols: [protocol] } }, providers: { local: { baseUrl: 'http://127.0.0.1:1', endpointStyle: 'standard', protocols: [protocol], authMode: 'none' } }, activeModel: 'only' };
}
export const claudeSuccess = () => Response.json({ id: 'msg-handwritten', type: 'message', role: 'assistant', model: 'vendor-model', content: [{ type: 'text', text: 'hello 🌍' }], stop_reason: 'end_turn', stop_sequence: null, usage: { input_tokens: 7, output_tokens: 3 } });
export const send = (app, more = {}, signal) => app.request('/v1/messages', { method: 'POST', signal, headers: { 'content-type': 'application/json' }, body: JSON.stringify({ model: 'alias', max_tokens: 64, messages: [{ role: 'user', content: 'hello' }], ...more }) });
