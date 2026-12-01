import assert from 'node:assert/strict';
import { test } from 'node:test';
import { encode, decode } from '../../adapters/guests/graph.mjs';

test('external guest transport retains clone graph and primitive identities', () => {
  const buffer = new ArrayBuffer(32), shared = { u: undefined, n: -0, nan: NaN, big: 9007199254740993n, text: '\ud800x\udfff' };
  const source = { shared, alias: shared, map: new Map(), set: new Set([shared]), date: new Date(NaN), rx: /x/gi, sparse: new Array(4), buffer, view: new Uint16Array(buffer, 4, 3), data: new DataView(buffer, 1, 8), error: new TypeError('failure', { cause: shared }) };
  source.self = source; source.map.set(shared, source); source.sparse[3] = shared;
  const result = decode(encode(structuredClone(source)));
  assert.equal(result.self, result);
  assert.equal(result.alias, result.shared);
  assert.equal(result.map.get(result.shared), result);
  assert(result.set.has(result.shared));
  assert(Object.hasOwn(result.shared, 'u'));
  assert(Object.is(result.shared.n, -0)); assert(Number.isNaN(result.shared.nan));
  assert.equal(result.shared.big, 9007199254740993n); assert.equal(result.shared.text, source.shared.text);
  assert(!(0 in result.sparse)); assert.equal(result.sparse[3], result.shared);
  assert.equal(result.view.buffer, result.buffer); assert.equal(result.data.buffer, result.buffer);
  assert.equal(result.view.byteOffset, 4); assert.equal(result.data.byteOffset, 1);
  assert(Number.isNaN(result.date.getTime())); assert.equal(result.rx.source, 'x'); assert.equal(result.rx.flags, 'gi');
  assert.equal(result.error.name, 'TypeError'); assert.equal(result.error.cause, result.shared);
});
