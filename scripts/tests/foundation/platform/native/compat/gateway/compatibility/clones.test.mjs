import assert from 'node:assert/strict';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import test from 'node:test';
import { factories } from '../support/legacy.mjs';

test('CLONE-alias-cycle/types: actual existing runHookInSandbox API against future Go guest bridge', async t => {
  const api = await factories(); t.after(() => api.close());
  const { runHookInSandbox } = await import(pathToFileURL(path.join(api.context.adapterRoot, 'scripts/lib/clients/plugins/runtime/runtime.mjs')).href);
  const shared = { label: 'alias' }; const bytes = new ArrayBuffer(16); const view = new Uint8Array(bytes, 4, 4); view.set([3, 4, 5, 6]);
  const input = { missingValue: undefined, zero: -0, nan: NaN, inf: Infinity, big: 9007199254740993n, utf16: String.fromCharCode(0xd800), sparse: [, undefined, null], a: shared, b: shared, date: new Date(1700000000000), map: new Map([[shared, 'mapped']]), set: new Set([shared]), regex: /ab/giu, bytes, view, error: new TypeError('synthetic', { cause: new Error('cause') }) };
  input.self = input; input.regex.lastIndex = 3;
  const result = runHookInSandbox({ source: 'function onRequest(value){return value;}', hook: 'onRequest', args: [input] });
  assert.equal(result.ok, true); const output = result.value;
  assert.equal(Object.hasOwn(output, 'missingValue'), true); assert.equal(output.missingValue, undefined);
  assert(Object.is(output.zero, -0)); assert(Number.isNaN(output.nan)); assert.equal(output.inf, Infinity); assert.equal(output.big, 9007199254740993n);
  assert.equal(output.utf16.charCodeAt(0), 0xd800); assert.equal(Object.hasOwn(output.sparse, 0), false); assert.equal(Object.hasOwn(output.sparse, 1), true);
  assert.equal(output.a, output.b); assert.equal(output.self, output); assert.equal(output.map.get(output.a), 'mapped'); assert(output.set.has(output.a));
  assert.equal(output.date.getTime(), 1700000000000); assert.equal(output.regex.source, 'ab'); assert.equal(output.regex.flags, 'giu'); assert.equal(output.regex.lastIndex, 0);
  assert.equal(output.view.buffer, output.bytes); assert.equal(output.view.byteOffset, 4); assert.deepEqual([...output.view], [3, 4, 5, 6]);
  assert.equal(output.error.name, 'TypeError'); assert.equal(output.error.message, 'synthetic'); assert.equal(output.error.cause.message, 'cause');
  assert.notEqual(output.a, input.a); api.requireNative();
});

test('CLONE-uncloneable versus JS-guest-throw: public failure categories remain distinct', async t => {
  const api = await factories(); t.after(() => api.close());
  const { runHookInSandbox } = await import(pathToFileURL(path.join(api.context.adapterRoot, 'scripts/lib/clients/plugins/runtime/runtime.mjs')).href);
  const clone = runHookInSandbox({ source: 'function onRequest(){return function(){};}', hook: 'onRequest' });
  const thrown = runHookInSandbox({ source: 'function onRequest(){throw new Error("synthetic-throw");}', hook: 'onRequest' });
  assert.equal(clone.ok, false); assert.match(clone.error, /hook result is not cloneable/u);
  assert.equal(thrown.ok, false); assert.match(thrown.error, /hook onRequest threw/u); api.requireNative();
});
