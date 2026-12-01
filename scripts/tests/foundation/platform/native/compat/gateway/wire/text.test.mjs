import assert from 'node:assert/strict';
import test from 'node:test';
import { factories, registry } from '../support/legacy.mjs';
import { assertJSON, protocols, request, vendor } from './frames.mjs';

for (const intake of protocols) for (const upstream of protocols) {
  test(`WIRE-${intake}-${upstream}-JSON-text: actual legacy factory backed by Go`, async t => {
    const api = await factories(); t.after(() => api.close()); const calls = [];
    const { app, decisions } = api.createRoutingGatewayApp({ registry: registry(upstream), env: {},
      fetchImpl: async (url, init) => { calls.push({ url: String(url), body: JSON.parse(init.body), headers: new Headers(init.headers) }); return vendor(upstream, false); }
    });
    const [url, body] = request(intake, false);
    const response = await app.request(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
    assert.equal(response.status, 200); assert.equal(calls.length, 1);
    assertJSON(assert, intake, await response.json());
    if (upstream === 'gemini') {
      assert.equal(new URL(calls[0].url).pathname, '/v1beta/models/vendor-model:generateContent');
      assert.equal(Object.hasOwn(calls[0].body, 'model'), false); assert.equal(Object.hasOwn(calls[0].body, 'stream'), false);
    } else {
      assert.equal(new URL(calls[0].url).pathname, { claude: '/v1/messages', 'openai-chat': '/v1/chat/completions', 'openai-response': '/v1/responses' }[upstream]);
      assert.equal(calls[0].body.model, 'vendor-model');
    }
    assert.equal(decisions.length, 1); assert.equal(decisions[0].status, 200); api.requireNative();
  });
}
