// Transport only. No AIOS policy, registry, configuration or provider imports.
// Structured clone performs admission; this codec preserves its reference graph.
export function encode(value) {
  const nodes = [], seen = new Map();
  function ref(x) {
    if (x === undefined) return { tag: 'undefined' };
    if (x === null) return { tag: 'null' };
    if (typeof x === 'string') return { tag: 'string', units: Array.from({ length: x.length }, (_, i) => x.charCodeAt(i)) };
    if (typeof x === 'boolean') return { tag: 'boolean', value: x };
    if (typeof x === 'number') {
      const bytes = Buffer.alloc(8); bytes.writeDoubleBE(x);
      return { tag: 'number', bits: bytes.toString('hex') };
    }
    if (typeof x === 'bigint') return { tag: 'bigint', value: String(x) };
    if (typeof x !== 'object') throw new DOMException('Value is not cloneable', 'DataCloneError');
    if (seen.has(x)) return { ref: seen.get(x) };
    const id = nodes.length; seen.set(x, id);
    const node = { id }; nodes.push(node);
    if (Array.isArray(x)) Object.assign(node, { tag: 'array', length: x.length, fields: Object.keys(x).map(k => [ref(k), ref(x[k])]) });
    else if (x instanceof Map) Object.assign(node, { tag: 'map', entries: [...x].map(([k, v]) => [ref(k), ref(v)]) });
    else if (x instanceof Set) Object.assign(node, { tag: 'set', values: [...x].map(ref) });
    else if (x instanceof Date) Object.assign(node, { tag: 'date', time: ref(x.getTime()) });
    else if (x instanceof RegExp) Object.assign(node, { tag: 'regexp', source: ref(x.source), flags: x.flags });
    else if (x instanceof ArrayBuffer) Object.assign(node, { tag: 'buffer', bytes: Buffer.from(x).toString('base64') });
    else if (ArrayBuffer.isView(x)) Object.assign(node, { tag: 'view', type: x.constructor.name, buffer: ref(x.buffer), offset: x.byteOffset, length: x instanceof DataView ? x.byteLength : x.length });
    else if (x instanceof Error) {
      Object.assign(node, { tag: 'error', name: x.name, message: ref(x.message), stack: ref(x.stack) });
      if (Object.hasOwn(x, 'cause')) node.cause = ref(x.cause);
    } else Object.assign(node, { tag: 'object', fields: Object.keys(x).map(k => [ref(k), ref(x[k])]) });
    return { ref: id };
  }
  const root = ref(value);
  return { schema: 'aios.external-guest.graph.v1', root, nodes };
}

export function decode(graph) {
  if (graph?.schema !== 'aios.external-guest.graph.v1' || !Array.isArray(graph.nodes)) throw new TypeError('Invalid guest graph');
  const nodes = graph.nodes, values = new Map();
  const views = { Int8Array, Uint8Array, Uint8ClampedArray, Int16Array, Uint16Array, Int32Array, Uint32Array, Float32Array, Float64Array, BigInt64Array, BigUint64Array, DataView };
  const errors = { Error, EvalError, RangeError, ReferenceError, SyntaxError, TypeError, URIError };
  function value(r) {
    if (Object.hasOwn(r, 'ref')) return object(r.ref);
    switch (r.tag) {
      case 'undefined': return undefined;
      case 'null': return null;
      case 'string': { let out = ''; for (let i = 0; i < r.units.length; i += 4096) out += String.fromCharCode(...r.units.slice(i, i + 4096)); return out; }
      case 'boolean': return r.value;
      case 'number': return Buffer.from(r.bits, 'hex').readDoubleBE();
      case 'bigint': return BigInt(r.value);
      case 'uncloneable-function': return () => {};
      case 'uncloneable-symbol': return Symbol();
      default: throw new TypeError('Unknown guest graph primitive');
    }
  }
  function object(id) {
    if (values.has(id)) return values.get(id);
    const n = nodes[id];
    if (!n || n.id !== id) throw new TypeError('Invalid guest graph reference');
    let x;
    switch (n.tag) {
      case 'object': x = {}; break;
      case 'array': x = new Array(n.length); break;
      case 'map': x = new Map(); break;
      case 'set': x = new Set(); break;
      case 'date': x = new Date(value(n.time)); break;
      case 'regexp': x = new RegExp(value(n.source), n.flags); break;
      case 'buffer': { const b = Buffer.from(n.bytes, 'base64'); x = b.buffer.slice(b.byteOffset, b.byteOffset + b.byteLength); break; }
      case 'view': {
        const Type = Object.hasOwn(views, n.type) ? views[n.type] : null;
        if (!Type) throw new TypeError('Unknown guest view');
        x = new Type(value(n.buffer), n.offset, n.length); break;
      }
      case 'error': { const Type = Object.hasOwn(errors, n.name) ? errors[n.name] : Error; x = new Type(value(n.message)); break; }
      default: throw new TypeError('Unknown guest graph object');
    }
    values.set(id, x);
    if (n.fields) for (const [k, v] of n.fields) Object.defineProperty(x, value(k), { value: value(v), writable: true, configurable: true, enumerable: true });
    if (n.entries) for (const [k, v] of n.entries) x.set(value(k), value(v));
    if (n.values) for (const v of n.values) x.add(value(v));
    if (n.tag === 'error') {
      x.stack = value(n.stack);
      if (Object.hasOwn(n, 'cause')) Object.defineProperty(x, 'cause', { value: value(n.cause), writable: true, configurable: true });
    }
    return x;
  }
  return value(graph.root);
}
