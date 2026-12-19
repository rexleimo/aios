const HOST_MODULE = 'aios';
const HOST_IMPORTS = ['input_size', 'input_byte', 'output_byte', 'inbox_byte'];
const INBOX_WRITE = 'inbox.write';
const OUTPUT_LIMIT = 65536;
const INBOX_LIMIT = 1024;

function toModuleBytes(bytes) {
  if (bytes instanceof Uint8Array) return bytes;
  if (ArrayBuffer.isView(bytes)) {
    return new Uint8Array(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  }
  if (bytes instanceof ArrayBuffer) return new Uint8Array(bytes);
  throw new TypeError('plugin-bytes-invalid');
}

function decodeUtf8(byteArray) {
  const decoder = new TextDecoder('utf-8', { fatal: true });
  try {
    return decoder.decode(byteArray);
  } catch (cause) {
    throw new Error('plugin-invalid-utf8', { cause });
  }
}

function assertDeclarations(module) {
  for (const imported of WebAssembly.Module.imports(module)) {
    const declared =
      imported.module === HOST_MODULE &&
      imported.kind === 'function' &&
      HOST_IMPORTS.includes(imported.name);
    if (!declared) {
      throw new Error('plugin-import-rejected', {
        cause: { module: imported.module, name: imported.name, kind: imported.kind },
      });
    }
  }

  const entry = WebAssembly.Module.exports(module).find((item) => item.name === 'run');
  if (!entry || entry.kind !== 'function') {
    throw new Error('plugin-entry-missing');
  }
}

function byteValue(value) {
  if (!Number.isInteger(value) || value < 0 || value > 255) {
    throw new Error('plugin-byte-out-of-range');
  }
  return value;
}

export async function runWasm(bytes, input, grants) {
  if (typeof input !== 'string') throw new TypeError('plugin-input-invalid');
  if (!Array.isArray(grants)) throw new TypeError('plugin-grants-invalid');

  const module = await WebAssembly.compile(toModuleBytes(bytes));
  assertDeclarations(module);

  const inputBytes = new TextEncoder().encode(input);
  const inboxAllowed = grants.includes(INBOX_WRITE);
  const outputBytes = [];
  const inboxBytes = [];

  const imports = {
    [HOST_MODULE]: {
      input_size() {
        return inputBytes.length;
      },
      input_byte(index) {
        const position = index | 0;
        if (position < 0 || position >= inputBytes.length) return -1;
        return inputBytes[position];
      },
      output_byte(value) {
        if (outputBytes.length >= OUTPUT_LIMIT) {
          throw new Error('plugin-output-limit-exceeded');
        }
        outputBytes.push(byteValue(value));
      },
      inbox_byte(value) {
        if (!inboxAllowed) throw new Error('plugin-permission-denied');
        if (inboxBytes.length >= INBOX_LIMIT) {
          throw new Error('plugin-inbox-limit-exceeded');
        }
        inboxBytes.push(byteValue(value));
      },
    },
  };

  const instance = await WebAssembly.instantiate(module, imports);
  const run = instance.exports.run;
  if (typeof run !== 'function') throw new Error('plugin-entry-missing');
  if (run.length !== 0) throw new Error('plugin-entry-invalid');

  run();

  return {
    output: decodeUtf8(Uint8Array.from(outputBytes)),
    inbox: decodeUtf8(Uint8Array.from(inboxBytes)),
  };
}
