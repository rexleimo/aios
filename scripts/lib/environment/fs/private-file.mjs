import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { resolveNativeRuntime } from '../../foundation/platform/native-runtime.mjs';

const root = fs.realpathSync(fileURLToPath(new URL('../../../../', import.meta.url)));
const failure = code => Object.assign(new Error('Private backup creation failed; original configuration preserved.'), { code });

// Public callers must validate before normalization can erase malformed components.
export function validatePrivatePath(file) {
  if (process.platform === 'win32' && (typeof file !== 'string' || !file.isWellFormed())) throw failure('EINVAL');
}

async function writeExclusive(file, data, options) {
  // POSIX retains the original promises API and its exact caller-supplied options.
  if (process.platform !== 'win32') return fs.promises.writeFile(file, data, options);
  validatePrivatePath(file);
  if (options?.flag !== 'wx' || options?.mode !== 0o600) throw failure('EINVAL');
  // Node resolves drive-relative paths using caller per-drive cwd, and rooted
  // paths using caller current drive. Fully qualified input stays raw so native
  // UNC/device/ADS and lexical barriers still receive the original components.
  const qualified = path.isAbsolute(file) && path.parse(file).root.length > 1;
  const target = qualified ? file : path.resolve(file);
  const binary = resolveNativeRuntime(root, { command: 'cli', completeArtifact: true });
  if (!binary) throw failure('NATIVE_PRIVATE_FILE_UNAVAILABLE');
  const input = typeof data === 'string' ? Buffer.from(data, options.encoding || 'utf8') : Buffer.from(data);
  const result = spawnSync(binary, ['cli', 'private-file', 'create', target], {
    input, windowsHide: true, timeout: 15000, maxBuffer: 4096, encoding: 'utf8',
  });
  let metadata;
  try { metadata = JSON.parse(result.stdout); } catch { /* Missing/old commands fail closed. */ }
  if (result.error || result.signal || result.status !== 0) throw failure(metadata?.code === 'EEXIST' ? 'EEXIST' : 'EPRIVATEFILE');
  if (metadata?.schemaVersion !== 1 || metadata.private !== true || metadata.bytes !== input.length) throw failure('EPRIVATEFILE');
}

// Dynamic boundary also hosts existing callers' asynchronous collision/edit probes.
export const privateFiles = { writeExclusive };
