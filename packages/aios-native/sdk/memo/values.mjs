// Lossless values for Memo ABI v1. No domain rules or filesystem behavior here.
import { nativeValue } from './adapters/native-values.mjs';
const vectorTypes = new Map([
  ['Int8Array', Int8Array], ['Uint8Array', Uint8Array], ['Uint8ClampedArray', Uint8ClampedArray],
  ['Int16Array', Int16Array], ['Uint16Array', Uint16Array], ['Int32Array', Int32Array],
  ['Uint32Array', Uint32Array], ['Float32Array', Float32Array], ['Float64Array', Float64Array],
  ['BigInt64Array', BigInt64Array], ['BigUint64Array', BigUint64Array],
]);
const numberBits = value => { const bytes = Buffer.allocUnsafe(8); bytes.writeDoubleBE(value); return bytes.toString('hex'); };
const fromBits = bits => {
  if (typeof bits !== 'string' || !/^[0-9a-f]{16}$/u.test(bits)) throw new TypeError('Invalid Memo number bits');
  return Buffer.from(bits, 'hex').readDoubleBE();
};
const stringBytes = text => Buffer.from(text, 'utf16le').toString('base64');
const bytesOf = raw => {
  if (typeof raw !== 'string') throw new TypeError('Invalid Memo byte payload');
  const bytes = Buffer.from(raw, 'base64');
  if (bytes.toString('base64') !== raw) throw new TypeError('Invalid Memo base64 payload');
  return bytes;
};

export function encodeValue(value, registerHandle, active = new Set()) {
  if (value === undefined) return { t: 'undefined' };
  if (value === null) return { t: 'null' };
  if (typeof value === 'boolean') return { t: 'bool', v: value };
  if (typeof value === 'number') return { t: 'number', v: numberBits(value) };
  if (typeof value === 'bigint') return { t: 'bigint', v: String(value) };
  if (typeof value === 'string') return { t: 'string', v: stringBytes(value) };
  if (typeof value === 'function') {
    if (!registerHandle) throw new TypeError('Memo callback session is required');
    return { t: 'handle', v: registerHandle(value) };
  }
  if (typeof value !== 'object') throw new TypeError(`Unsupported Memo value: ${typeof value}`);
  const native = nativeValue(value);
  if (native) return { t: 'handle', v: native };
  if (active.has(value)) throw new TypeError('Converting circular structure to JSON');
  active.add(value);
  try {
    if (value instanceof Error) return { t: 'error', v: encodeError(value, registerHandle, active) };
    if (value instanceof Date) return { t: 'date', v: numberBits(value.getTime()) };
    if (Buffer.isBuffer(value)) return { t: 'vector', v: ['Buffer', value.toString('base64')] };
    if (ArrayBuffer.isView(value)) {
      const kind = value instanceof DataView ? 'DataView' : value.constructor.name;
      if (kind !== 'DataView' && !vectorTypes.has(kind)) throw new TypeError(`Unsupported Memo vector: ${kind}`);
      return { t: 'vector', v: [kind, Buffer.from(value.buffer, value.byteOffset, value.byteLength).toString('base64')] };
    }
    const encode = item => encodeValue(item, registerHandle, active);
    if (Array.isArray(value)) return { t: 'array', v: Array.from(value, encode) };
    if (value instanceof Map) return { t: 'map', v: [...value].map(([key, item]) => [encode(key), encode(item)]) };
    if (value instanceof Set) return { t: 'set', v: [...value].map(encode) };
    return { t: 'object', v: Object.keys(value).map(key => [encode(key), encode(value[key])]) };
  } finally { active.delete(value); }
}

export function decodeValue(value, resolveHandle) {
  if (!value || typeof value.t !== 'string') throw new TypeError('Invalid Memo value envelope');
  switch (value.t) {
    case 'undefined': return undefined;
    case 'null': return null;
    case 'bool': if (typeof value.v !== 'boolean') throw new TypeError('Invalid Memo boolean'); return value.v;
    case 'number': return fromBits(value.v);
    case 'date': return new Date(fromBits(value.v));
    case 'error': return decodeError(value.v, resolveHandle);
    case 'bigint': if (typeof value.v !== 'string' || !/^-?(?:0|[1-9][0-9]*)$/u.test(value.v)) throw new TypeError('Invalid Memo BigInt'); return BigInt(value.v);
    case 'string': { const bytes = bytesOf(value.v); if (bytes.length % 2) throw new TypeError('Invalid Memo UTF-16 length'); return bytes.toString('utf16le'); }
    case 'array': return value.v.map(item => decodeValue(item, resolveHandle));
    case 'set': return new Set(value.v.map(item => decodeValue(item, resolveHandle)));
    case 'map': return new Map(value.v.map(([key, item]) => [decodeValue(key, resolveHandle), decodeValue(item, resolveHandle)]));
    case 'object': {
      const result = {};
      for (const [keyValue, item] of value.v) {
        const key = decodeValue(keyValue, resolveHandle);
        if (typeof key !== 'string') throw new TypeError('Invalid Memo property key');
        Object.defineProperty(result, key, { value: decodeValue(item, resolveHandle), writable: true, enumerable: true, configurable: true });
      }
      return result;
    }
    case 'handle': if (!resolveHandle) throw new TypeError('Memo handle resolver is unavailable'); return resolveHandle(...value.v);
    case 'vector': {
      const [kind, raw] = value.v, bytes = bytesOf(raw);
      if (kind === 'Buffer') return Buffer.from(bytes);
      const buffer = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength);
      if (kind === 'DataView') return new DataView(buffer);
      const Constructor = vectorTypes.get(kind);
      if (!Constructor || bytes.length % Constructor.BYTES_PER_ELEMENT) throw new TypeError('Invalid Memo vector kind or byte count');
      return new Constructor(buffer);
    }
    default: throw new TypeError(`Unsupported Memo value tag: ${value.t}`);
  }
}

export function encodeError(error, registerHandle, active = new Set()) {
  const own = {};
  for (const key of Object.getOwnPropertyNames(Object(error))) {
    if (key === 'stack' || key === 'name' || key === 'message') continue;
    Object.defineProperty(own, key, { value: error[key], enumerable: true });
  }
  return { name: String(error?.name || 'Error'), message: String(error?.message ?? error), own: encodeValue(own, registerHandle, active) };
}

export function decodeError(failure, resolveHandle) {
  const constructors = new Map([['Error', Error], ['TypeError', TypeError], ['RangeError', RangeError], ['SyntaxError', SyntaxError]]);
  const Constructor = constructors.get(failure?.name) || Error;
  const error = new Constructor(String(failure?.message || ''));
  if (failure?.name && !constructors.has(failure.name)) error.name = failure.name;
  const own = failure?.own ? decodeValue(failure.own, resolveHandle) : {};
  for (const key of Object.keys(own)) Object.defineProperty(error, key, { value: own[key], writable: true, enumerable: true, configurable: true });
  return error;
}
