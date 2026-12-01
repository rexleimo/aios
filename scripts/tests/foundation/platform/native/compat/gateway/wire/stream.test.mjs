import assert from 'node:assert/strict';
import test from 'node:test';
import { factories, registry } from '../support/legacy.mjs';
import { protocols, request, vendor } from './frames.mjs';

for (const intake of protocols) for (const upstream of protocols) {
  test(`WIRE-${intake}-${upstream}-SSE-text: actual Go-backed factory emits before natural EOF`, { timeout: 20000 }, async t => {
    const api = await factories(); t.after(() => api.close()); let release, released = false;
    const hold = new Promise(resolve => { release = () => { released = true; resolve(); }; });
    const { app } = api.createRoutingGatewayApp({ registry: registry(upstream), env: {}, fetchImpl: async () => vendor(upstream, true, hold) });
    try {
      const [url, body] = request(intake, true);
      const response = await app.request(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
      assert.equal(response.status, 200); assert.match(response.headers.get('content-type'), /^text\/event-stream\b/u);
      const reader = response.body.getReader(); const decoder = new TextDecoder('utf-8', { fatal: true }); let wire = '';
      while (!wire.includes('hello')) { const part = await reader.read(); assert.equal(part.done, false); wire += decoder.decode(part.value, { stream: true }); }
      assert.equal(released, false, 'Must emit text before upstream natural EOF'); release();
      for (;;) { const part = await reader.read(); if (part.done) break; wire += decoder.decode(part.value, { stream: true }); } wire += decoder.decode();
      const data = wire.split(/\r?\n/u).filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart());
      const objects = data.filter(value => value !== '[DONE]').map(value => JSON.parse(value));
      if (intake === 'claude') {
        assert.equal(objects.filter(item => item.type === 'content_block_delta').map(item => item.delta.text ?? '').join(''), 'hello 🌍');
        assert.equal(objects.at(-1).type, 'message_stop'); assert.equal(objects.find(item => item.type === 'message_delta').delta.stop_reason, 'end_turn');
      } else if (intake === 'openai-chat') {
        assert.equal(objects.flatMap(item => item.choices ?? []).map(item => item.delta?.content ?? '').join(''), 'hello 🌍');
        assert.equal(data.at(-1), '[DONE]'); assert(objects.some(item => item.choices?.[0]?.finish_reason === 'stop'));
      } else if (intake === 'openai-response') {
        assert.equal(objects.filter(item => item.type === 'response.output_text.delta').map(item => item.delta).join(''), 'hello 🌍');
        assert.equal(objects.at(-1).type, 'response.completed'); assert.equal(objects.at(-1).response.status, 'completed');
      } else {
        assert.equal(objects.flatMap(item => item.candidates?.[0]?.content?.parts ?? []).map(item => item.text ?? '').join(''), 'hello 🌍');
        assert.equal(objects.at(-1).candidates[0].finishReason, 'STOP');
      }
      api.requireNative();
    } finally { if (!released) release(); }
  });
}
