import { invokePrimitive } from './worker.mjs';
import { encode } from './graph.mjs';

// Values stay in the original caller. This adapter executes primitives only;
// admission, chain order, protected fields and fallback decisions belong to Go.
export class CallerValues {
  #values = new Map();
  #next = 0;
  retain(value) {
    const id = String(++this.#next);
    this.#values.set(id, value);
    const kind = value === null ? 'null' : Array.isArray(value) ? 'array' : typeof value;
    return { id, kind };
  }
  value(view) {
    if (!this.#values.has(view.id)) throw new TypeError('Unknown caller value view');
    return this.#values.get(view.id);
  }
  execute(request) {
    if (request.operation === 'invoke') {
      return invokePrimitive(request, () => request.arguments.map(view => this.value(view)), value => this.retain(value));
    }
    if (request.operation === 'property-json') {
      const text = JSON.stringify(this.value(request.view)[request.key]);
      return { phase: 'complete', defined: text !== undefined, text: text ?? '' };
    }
    if (request.operation === 'export') return { phase: 'complete', graph: encode(this.value(request.view)) };
    if (request.operation === 'clone') return { phase: 'complete', graph: encode(structuredClone(this.value(request.view))) };
    if (request.operation === 'release') {
      for (const view of request.arguments) this.#values.delete(view.id);
      return { phase: 'complete' };
    }
    throw new TypeError('Unknown caller primitive');
  }
  dispose() { this.#values.clear(); }
}
