import assert from 'node:assert/strict';
import test from 'node:test';
import { createRequire } from 'node:module';
import { once } from 'node:events';
import { deflateSync } from 'node:zlib';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { openWire } from '../fixtures/wire.mjs';
import { openPages } from '../fixtures/pages.mjs';
import { crc32, decodePNG } from '../fixtures/png.mjs';
import { findRoot } from './snapshot.mjs';
import { identity } from '../fixtures/owned.mjs';
import { openRelay } from '../fixtures/relay.mjs';
import fs from 'node:fs';

const root = await findRoot(path.dirname(fileURLToPath(import.meta.url)));
const fixtureIdentity = await identity(process.pid);
const observations = [], outcomes = [];
const reportPath = process.env.BROWSER_NATIVE_FIXTURE_REPORT;
if (reportPath) {
  assert.equal(path.dirname(path.resolve(reportPath)), path.join(root, '.aios/planning/go-native'));
  assert.match(path.basename(reportPath), /^browser-native-test-fixture-run-[a-z0-9-]+\.json$/);
  process.once('exit', exitCode => fs.writeFileSync(reportPath, JSON.stringify({ exitCode, fixtureIdentity, observations, outcomes }, null, 2), { flag: 'wx' }));
}

test('FX-WIRE-001 actual loopback CDP envelopes, barriers and joined sockets', { timeout: 10000 }, async t => {
  const fixture = await openWire(root);
  const require = createRequire(path.join(root, 'mcp-server/package.json'));
  const WebSocket = require('ws');
  const client = new WebSocket(fixture.wsURL);
  const received = [];
  client.on('message', bytes => received.push(JSON.parse(bytes)));
  try {
    await once(client, 'open');
    client.send(JSON.stringify({ id: 1, sessionId: 'managed', method: 'Fixture.same', params: {} }));
    client.send(JSON.stringify({ id: 2, sessionId: 'managed', method: 'Fixture.same', params: {} }));
    const first = await fixture.next(frame => frame.method === 'Fixture.same');
    const second = await fixture.next(frame => frame.method === 'Fixture.same');
    assert.notEqual(first.frame.id, second.frame.id, 'barriers consume distinct actual requests');
    fixture.event(first, 'Network.loadingFinished', { requestId: 'owned' });
    fixture.reply(second, { order: 2 });
    fixture.reply(first, { order: 1 });
    while (received.length < 3) await once(client, 'message');
    assert.deepEqual(received, [
      { method: 'Network.loadingFinished', params: { requestId: 'owned' }, sessionId: 'managed' },
      { id: 2, sessionId: 'managed', result: { order: 2 } },
      { id: 1, sessionId: 'managed', result: { order: 1 } },
    ]);
  } finally {
    const clientJoined = once(client, 'close'); client.close(); await clientJoined;
    const closed = { ...await fixture.close(), fixtureIdentity };
    observations.push(closed); t.diagnostic(JSON.stringify(closed));
  }
  outcomes.push({ id: 'FX-WIRE-001', status: 'PASS' });
});

test('FX-PAGES-001 real owned HTTP observations and releaseable request barrier', { timeout: 10000 }, async t => {
  const fixture = await openPages();
  try {
    const page = await (await fetch(fixture.origin + '/page')).text();
    assert.ok(page.includes('Browser Fixture Ω😀'));
    const waiting = fixture.waitForBarrier();
    const response = fetch(fixture.origin + '/barrier');
    await waiting; fixture.release();
    assert.equal(await (await response).text(), 'released');
    const observed = fixture.until(events => events.some(event => event.kind === 'independent-observation'));
    const posted = await fetch(fixture.origin + '/event', { method: 'POST', body: JSON.stringify({ kind: 'independent-observation', value: 'A😀B' }) });
    assert.equal(await posted.text(), 'recorded');
    assert.deepEqual(await observed, [{ kind: 'independent-observation', value: 'A😀B' }]);
  } finally {
    const closed = { ...await fixture.close(), fixtureIdentity };
    observations.push(closed); t.diagnostic(JSON.stringify(closed));
  }
  outcomes.push({ id: 'FX-PAGES-001', status: 'PASS' });
});

test('FX-PNG-001 independent PNG geometry/pixel decoding and corrupt CRC refusal', () => {
  const chunk = (type, data) => {
    const bytes = Buffer.alloc(data.length + 12);
    bytes.writeUInt32BE(data.length); bytes.write(type, 4); data.copy(bytes, 8);
    bytes.writeUInt32BE(crc32(bytes.subarray(4, bytes.length - 4)), bytes.length - 4);
    return bytes;
  };
  const header = Buffer.from([0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0]);
  const png = Buffer.concat([Buffer.from('89504e470d0a1a0a', 'hex'), chunk('IHDR', header),
    chunk('IDAT', deflateSync(Buffer.from([0, 220, 20, 60, 255]))), chunk('IEND', Buffer.alloc(0))]);
  const image = decodePNG(png.toString('base64'));
  assert.equal(image.width, 1); assert.equal(image.height, 1);
  assert.deepEqual(image.pixel(0, 0), [220, 20, 60]);
  png[29] ^= 1;
  assert.throws(() => decodePNG(png.toString('base64')), /CRC/);
  outcomes.push({ id: 'FX-PNG-001', status: 'PASS' });
});

test('FX-RELAY-001 actual transparent CDP forwarding, barrier and socket joins', { timeout: 10000 }, async t => {
  const upstream = await openWire(root);
  const relay = await openRelay({ root, owned: { own() {} } }, upstream.wsURL);
  const require = createRequire(path.join(root, 'mcp-server/package.json'));
  const WebSocket = require('ws');
  const client = new WebSocket(relay.url.replace('http:', 'ws:') + '/relay');
  try {
    await once(client, 'open');
    client.send(JSON.stringify({ id: 9, method: 'Fixture.throughRelay', sessionId: 'own', params: {} }));
    const barrier = await relay.next(frame => frame.method === 'Fixture.throughRelay', 0);
    assert.equal(barrier.id, 9);
    const actual = await upstream.next(frame => frame.id === 9);
    const reply = once(client, 'message');
    upstream.reply(actual, { forwarded: true });
    assert.deepEqual(JSON.parse((await reply)[0]), { id: 9, sessionId: 'own', result: { forwarded: true } });
  } finally {
    const joined = once(client, 'close'); client.close(); await joined;
    await relay.close();
    const closed = { ...await upstream.close(), fixtureIdentity };
    observations.push(closed); t.diagnostic(JSON.stringify(closed));
  }
  outcomes.push({ id: 'FX-RELAY-001', status: 'PASS' });
});
