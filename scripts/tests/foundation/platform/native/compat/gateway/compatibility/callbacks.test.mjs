import assert from 'node:assert/strict';
import test from 'node:test';
import { claudeSuccess, factories, registry, send } from '../support/legacy.mjs';

test('JS-closure and JS-undefined-mutation: real legacy factory transports caller closure state', async t => {
  const api = await factories(); t.after(() => api.close());
  let captured = 0; const requests = [], contexts = [], observations = [];
  const built = api.createRoutingGatewayApp({ registry: registry(), env: {},
    pluginOnRequest(body, context) { body.captured = ++captured; contexts.push(context); return undefined; },
    fetchImpl: async (url, init) => { requests.push(JSON.parse(init.body)); return claudeSuccess(); },
    onDecision: row => { observations.push(['decision', built.decisions.length, Object.isFrozen(row)]); },
    onPluginUsage: row => { observations.push(['usage', built.decisions.length, Object.isFrozen(row)]); }
  });
  for (let index = 0; index < 2; index++) {
    const response = await send(built.app); assert.equal(response.status, 200); await response.text();
  }
  assert.deepEqual(requests.map(body => body.captured), [1, 2]);
  assert.deepEqual(contexts, [{ protocol: 'claude', client: '', role: '' }, { protocol: 'claude', client: '', role: '' }]);
  assert.deepEqual(observations, [['decision', 1, true], ['usage', 1, true], ['decision', 2, true], ['usage', 2, true]]);
  assert.equal(built.decisions.length, 2); api.requireNative();
});

for (const [name, value] of [['scalar-return', 17], ['array-return', []], ['null-return', null]]) {
  test('JS-' + name + ': retain actual callback mutation when replacement ineligible', async t => {
    const api = await factories(); t.after(() => api.close()); let outgoing;
    const { app } = api.createRoutingGatewayApp({ registry: registry(), env: {},
      pluginOnRequest(body) { body.changed = 'caller'; return value; },
      fetchImpl: async (url, init) => { outgoing = JSON.parse(init.body); return claudeSuccess(); }
    });
    assert.equal((await send(app)).status, 200); assert.equal(outgoing.changed, 'caller'); api.requireNative();
  });
}

test('JS-decision-throw: actual observer exception cannot append or rewrite a second row', async t => {
  const api = await factories(); t.after(() => api.close()); let usageCalls = 0;
  const built = api.createRoutingGatewayApp({ registry: registry(), env: {}, fetchImpl: async () => claudeSuccess(),
    onDecision() { throw new Error('synthetic-observer'); }, onPluginUsage() { usageCalls++; }
  });
  const response = await send(built.app); assert.equal(response.status, 500); await response.text();
  assert.equal(built.decisions.length, 1); assert.equal(built.decisions[0].status, 200);
  assert.equal(usageCalls, 0); api.requireNative();
});

test('JS-fetch-cancel: actual callback AbortSignal and late Response disposal', async t => {
  const api = await factories(); t.after(() => api.close());
  let entered, finish, observedSignal, cancelled = false, cancelledEvent;
  const disposed = new Promise(resolve => { cancelledEvent = resolve; });
  const barrier = new Promise(resolve => { entered = resolve; });
  const late = new Promise(resolve => { finish = resolve; });
  const { app, decisions } = api.createRoutingGatewayApp({ registry: registry(), env: {},
    fetchImpl: (url, options) => { observedSignal = options.signal; entered(); return late; }
  });
  const controller = new AbortController(); const pending = send(app, {}, controller.signal);
  await barrier; controller.abort(); const response = await pending;
  assert.equal(response.status, 499); assert.equal(observedSignal.aborted, true);
  finish(new Response(new ReadableStream({ cancel() { cancelled = true; cancelledEvent(); } }), { headers: { 'content-type': 'application/json' } }));
  await disposed;
  assert.equal(cancelled, true); assert.equal(decisions.length, 1); assert.equal(decisions[0].status, 499); api.requireNative();
});
