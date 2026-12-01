// Test-only differential oracle: call the shipped JavaScript public APIs.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import readline from 'node:readline';

let root = path.dirname(fileURLToPath(import.meta.url));
while (!fs.existsSync(path.join(root, 'scripts/lib/memory/memo/storage'))) {
  const parent = path.dirname(root);
  if (parent === root) throw new Error('repository root missing');
  root = parent;
}
const load = (name) => import(pathToFileURL(path.join(root, 'scripts/lib/memory/memo/storage', name)));
const [{ appendMemoEvent }, { collectEvents }, pinned, { withMemoStorageLock }, temporal, state, { getMemoStorageStatus }] = await Promise.all([
  load('events/events-write.mjs'), load('events/events-read.mjs'),
  load('govern/pinned.mjs'), load('base/lock.mjs'), load('govern/temporal.mjs'),
  import(pathToFileURL(path.join(root, 'scripts/lib/environment/aios/state-root.mjs'))),
  load('views/status.mjs'),
]);
const input = readline.createInterface({ input: process.stdin });
const iterator = input[Symbol.asyncIterator]();
const request = JSON.parse((await iterator.next()).value);
const { action, ...options } = request;
try {
  let result;
  if (action === 'append') result = await appendMemoEvent(options);
  else if (action === 'collect') result = (await collectEvents(options.workspaceRoot, options)).events;
  else if (action === 'status') {
    for (const key of ['AIOS_PROJECT_STATE_DIR', 'AIOS_HOME']) {
      if (Object.hasOwn(options.env || {}, key)) process.env[key] = options.env[key];
      else delete process.env[key];
    }
    result = await getMemoStorageStatus(options.workspaceRoot);
  }
  else if (action === 'temporal') result = temporal.filterTemporal(options.events, options);
  else if (action === 'dates') result = options.values.map(temporal.normalizeIsoTimestamp);
  else if (action === 'paths') result = {
    workspaceRoot: path.resolve(options.workspaceRoot || process.cwd()),
    stateRoot: state.resolveAiosStateRoot(options.workspaceRoot, options),
    memoRoot: state.resolveMemoRoot(options.workspaceRoot, options),
  };
  else if (action === 'pinned') {
    const fn = options.append ? pinned.appendPinnedMemo : pinned.writePinnedMemo;
    result = await fn(options.workspaceRoot, options);
  } else if (action === 'render') result = {
    rendered: pinned.renderPinnedBlock(options.content, options),
    receipt: pinned.pinnedServeReceipt(options.content, options),
    hash: pinned.pinnedContentHash(options.content),
  };
  else if (action === 'many') {
    result = [];
    for (let i = 0; i < options.count; i++) {
      result.push(await appendMemoEvent({ ...options, text: `js-${i}` }));
    }
  } else if (action === 'hold') {
    await withMemoStorageLock(options, async () => {
      console.log('locked');
      await iterator.next();
    });
    result = true;
  } else throw new Error(`unknown oracle action ${action}`);
  console.log(JSON.stringify({ result }));
} catch (error) {
  console.log(JSON.stringify({ error: { message: error.message, code: error.code, currentHash: error.currentHash } }));
  process.exitCode = 1;
} finally { input.close(); }
