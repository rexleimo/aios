import { createMemoProjections } from './projections.mjs';

let active, closing;
function client() {
  if (!active || closing) throw new Error('Memo native client is not installed for this caller');
  return active;
}
const facade = Object.freeze({
  call(...args) { return client().call(...args); },
  callSync(...args) { return client().callSync(...args); },
  runGui(...args) { return client().runGui(...args); },
});
const projections = createMemoProjections(facade, {
  namespaceLoader: module => import(new URL('../generated/modules/' + module, import.meta.url)),
});

// Binding is explicit and caller scoped. Importing a generated ESM module never
// opens a process, selects a backend, or falls back to the Node implementation.
export function installMemoNativeClient(value) {
  if (!value || typeof value.call !== 'function' || typeof value.callSync !== 'function' || typeof value.dispose !== 'function') throw new TypeError('Memo native client is required');
  if (closing || (active && active !== value)) throw new Error('Memo native client is already installed for this caller');
  active = value;
}
export async function closeMemoNativeClient() {
  if (closing) return closing;
  if (!active) return;
  const selected = active;
  closing = selected.dispose();
  try { await closing; } finally { active = undefined; closing = undefined; }
}
export function memoNamespace(module) { return projections.namespace(module); }
