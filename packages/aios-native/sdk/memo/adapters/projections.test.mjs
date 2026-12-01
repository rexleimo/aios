import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { NativeMemoClient } from '../client.mjs';
import { createMemoProjections } from './projections.mjs';

const binary = process.argv[2], frozen = process.env.AIOS_MEMO_ORACLE_ROOT;
assert.ok(binary && frozen);
const workspace = fs.mkdtempSync(path.join(process.env.TEMP, 'memo-projections-'));
const client = new NativeMemoClient({ executable: binary, cwd: workspace });
const projections = createMemoProjections(client, { sourceRoot: frozen });
let declarations = 0, semanticAssertions = 0;
try {
  for (const declaration of projections.declarations) {
    const original = await import(pathToFileURL(path.join(frozen, 'scripts/lib/memory/memo', declaration.module)));
    const namespace = projections.namespace(declaration.module), value = namespace[declaration.name];
    assert.equal(typeof value, typeof original[declaration.name], declaration.definition);
    if (typeof value === 'function') {
      assert.equal(value.constructor.name, original[declaration.name].constructor.name, declaration.definition);
      assert.equal(value.length, original[declaration.name].length, declaration.definition);
    } else assert.deepEqual(value, original[declaration.name], declaration.definition);
    declarations++;
  }
  assert.equal(declarations, 303);
  const embedding = projections.namespace('storage/mind/embedding.mjs');
  const originalEmbedding = await import(pathToFileURL(path.join(frozen, 'scripts/lib/memory/memo/storage/mind/embedding.mjs')));
  const nativeEmbedder = embedding.createHashLexicalEmbedder({ dims: 31 });
  assert.deepEqual(await nativeEmbedder.embedText('中文 compiler tokens'), await originalEmbedding.createHashLexicalEmbedder({ dims: 31 }).embedText('中文 compiler tokens')); semanticAssertions++;
  const index = projections.namespace('index.mjs'), storage = projections.namespace('storage.mjs');
  assert.equal(index.appendMemoEvent, storage.appendMemoEvent); semanticAssertions++;
  const loader = projections.namespace('cli/core/storage-api.mjs');
  assert.equal(await loader.loadMemoStorageApi(), storage); semanticAssertions++;
  const base = projections.namespace('storage/base/normalizers.mjs');
  assert.equal(base.normalizeLimit(12n), 12); semanticAssertions++;
} finally { await client.dispose(); fs.rmSync(workspace, { recursive: true, force: true }); }
process.stdout.write(JSON.stringify({ status: 'PASS', declarations, semanticAssertions, all212OperationsSemanticallyAccepted: false }) + '\n');
