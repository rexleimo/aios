// Private object bindings describe Go-backed methods; they carry no authority.
const nativeValues = new WeakMap();
export function bindNativeValue(value, kind, id) { nativeValues.set(value, [kind, id]); return value; }
export function nativeValue(value) { return nativeValues.get(value); }
