import vm from 'node:vm';
import fs from 'node:fs';
import { pathToFileURL } from 'node:url';
import { encode, decode } from './graph.mjs';

// Only the external interpreter primitives live here. Go chooses source,
// deadlines, error/fallback policy and owns process lifetime.
export function invokePrimitive(request, argumentsOf, project, loaded = () => {}) {
  let phase = 'context';
  try {
  const console = Object.freeze({ log() {}, warn() {}, error() {} });
  const context = vm.createContext(Object.freeze({ console }), { codeGeneration: { strings: false, wasm: false } });
  phase = 'compile';
  const script = new vm.Script(`(function(){ ${request.source}\n return typeof ${request.hook} === 'function' ? ${request.hook} : undefined; })()`, { filename: 'plugin-hook.js' });
  phase = 'load';
  const fn = script.runInContext(context, { timeout: request.loadTimeoutMs });
  if (typeof fn !== 'function') {
    return { phase: 'complete', value: project(undefined) };
  } else {
    loaded();
    phase = 'clone-arguments';
    const args = structuredClone(argumentsOf());
    phase = 'invoke';
    const result = fn(...args);
    phase = 'clone-result';
    const value = project(result === undefined ? undefined : structuredClone(result));
    return { phase: 'complete', value };
  }
  } catch (error) {
    return { phase, errorName: error?.name ?? 'Error', errorMessage: String(error?.message ?? error) };
  }
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  const request = JSON.parse(fs.readFileSync(0, 'utf8'));
  let result;
  if (!request.operation) {
    result = invokePrimitive(request, () => decode(request.arguments), encode,
      () => process.stderr.write('AIOS_GUEST_SOURCE_LOADED\n'));
  } else {
    let phase = request.operation === 'clone' ? 'clone-arguments' : 'json-serialize';
    try {
      const input = decode(request.arguments);
      const value = request.operation === 'clone' ? structuredClone(input) : input.map(value => JSON.stringify(value));
      result = { phase: 'complete', value: encode(value) };
    } catch (error) {
      result = { phase, errorName: error?.name ?? 'Error', errorMessage: String(error?.message ?? error) };
    }
  }
  process.stdout.write(JSON.stringify(result));
}
