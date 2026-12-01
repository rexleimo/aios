import path from 'node:path';
import { fileURLToPath } from 'node:url';
import manifest from '../generated/exports.json' with { type: 'json' };
import { decodeValue } from '../values.mjs';
import { bindNativeValue, nativeValue } from './native-values.mjs';

const defaultSourceRoot = fileURLToPath(new URL('../../../../..', import.meta.url));

function dirent(value) {
  const entry = { name: value.name };
  for (const method of ['isFile', 'isDirectory', 'isSymbolicLink', 'isBlockDevice', 'isCharacterDevice', 'isFIFO', 'isSocket']) {
    Object.defineProperty(entry, method, { value: () => value[method] === true });
  }
  return entry;
}
function prepare(descriptor, input) {
  const args = [...input];
  const ioIndex = descriptor.operationID === 'legacy:cli/core/run.mjs#runMemo' ? 1 : descriptor.module.startsWith('cli/commands/') ? 0 : null;
  if (ioIndex !== null && args[ioIndex]?.io) {
    const io = args[ioIndex].io, projected = { ...io };
    for (const key of ['log', 'error']) if (typeof io[key] === 'function') projected[key] = io[key].bind(io);
    args[ioIndex] = { ...args[ioIndex], io: projected };
  }
  if (descriptor.adapter === 'dirent-predicate' && typeof args[1] === 'function') {
    const predicate = args[1];
    args[1] = (file, entry) => Boolean(predicate(file, dirent(entry)));
  }
  if (['legacy:storage/views/query.mjs#searchMemoEvents', 'legacy:eval/recall-ab.mjs#measureArm'].includes(descriptor.operationID) && args[1]?.embedder && !nativeValue(args[1].embedder)) {
    const embedder = args[1].embedder;
    if (typeof embedder.embedText === 'function') args[1] = { ...args[1], embedder: { embedText: embedder.embedText.bind(embedder) } };
  }
  return args;
}

export function createMemoProjections(client, { sourceRoot = defaultSourceRoot, namespaceLoader } = {}) {
  if (!client || typeof client.call !== 'function' || typeof client.callSync !== 'function') throw new TypeError('Memo native client is required');
  const bindings = new Map(), modules = new Map();
  function embedder(descriptor) {
    if (descriptor === null) return null;
    const value = {
      name: descriptor.name,
      dims: descriptor.dims,
      async embedText(text) { return client.call('memo.v1:hash-lexical.embedText', [descriptor.dims, text]); },
    };
    return bindNativeValue(value, 'hash-lexical-embedder', String(descriptor.dims));
  }
  function invoke(descriptor, input) {
    if (descriptor.adapter === 'namespace') return namespaceLoader ? namespaceLoader('storage.mjs') : namespace('storage.mjs');
    if (descriptor.adapter === 'gui-lifecycle') {
      if (typeof client.runGui !== 'function') throw new Error('Memo native GUI lifecycle projection is unavailable');
      return client.runGui(...input);
    }
    const args = prepare(descriptor, input);
    if (descriptor.operationID === 'legacy:cli/surface/gui.mjs#buildMemoGuiLaunchPlan' && !args[1]?.aiosRootDir) args[1] = { ...args[1], aiosRootDir: path.resolve(sourceRoot, 'scripts/lib') };
    const result = descriptor.async || descriptor.returnsPromise ? client.call(descriptor.operationID, args) : client.callSync(descriptor.operationID, args);
    if (descriptor.operationID === 'legacy:storage/events/events-write.mjs#createMemoEvent') {
      // Go selects the fields. The synchronous projection restores caller-owned
      // references whose identity cannot survive a value transport round trip.
      for (const key of ['turn', 'legacy']) if (Object.hasOwn(result, key)) result[key] = input[0][key];
    }
    if (descriptor.adapter === 'embedder') return embedder(result);
    return result;
  }
  for (const descriptor of manifest.definitions) {
    let value;
    if (descriptor.kind === 'constant') {
      if (descriptor.runtimePath) value = path.resolve(sourceRoot, descriptor.runtimePath);
      else if (descriptor.regexp) value = new RegExp(descriptor.regexp.source, descriptor.regexp.flags);
      else value = decodeValue(descriptor.value);
      for (const keys of descriptor.frozen || []) {
        let target = value;
        for (const key of keys) target = target[key];
        Object.freeze(target);
      }
    } else {
      value = descriptor.async ? async function (...args) { return invoke(descriptor, args); } : function (...args) { return invoke(descriptor, args); };
      Object.defineProperty(value, 'name', { value: descriptor.name });
      Object.defineProperty(value, 'length', { value: descriptor.length });
    }
    bindings.set(descriptor.definition, value);
  }
  for (const declaration of manifest.declarations) {
    if (!modules.has(declaration.module)) modules.set(declaration.module, Object.create(null));
    Object.defineProperty(modules.get(declaration.module), declaration.name, { value: bindings.get(declaration.definition), enumerable: true });
  }
  for (const module of modules.values()) { Object.defineProperty(module, Symbol.toStringTag, { value: 'Module' }); Object.seal(module); }
  function namespace(module) { if (!modules.has(module)) throw new Error(`Unknown Memo projection module: ${module}`); return modules.get(module); }
  return Object.freeze({ namespace, declarations: manifest.declarations, definitions: manifest.definitions });
}
