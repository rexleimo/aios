import fs from 'node:fs';
import path from 'node:path';
import { randomUUID } from 'node:crypto';
import expected from './fixtures/expected.json' with { type: 'json' };
import { root, guard, unchanged, copyRuntime, copiedUnchanged, authorization, inventory, canonical } from './guard.mjs';
import { sandbox, runNative, dispose } from './lifetime.mjs';
import { classify, nativeArgs } from './contract.mjs';

// Closed public checker. Native execution belongs to parent, after all writers stop.
const record = { schemaVersion: 1, kind: 'team-native-public-native-observation',
  observedAt: new Date().toISOString(), fixedArgs: nativeArgs, expected,
  result: { code: 2, reason: 'not-started' }, nativeExecuted: false, receiptRef: null };
let box;
let run;
try {
  if (process.argv.length !== 2) throw new Error('public checker accepts no arguments or overrides');
  const authBefore = authorization();
  const before = guard();
  box = sandbox();
  const bundle = copyRuntime(before, box);
  record.before = before; record.authBefore = authBefore; record.bundle = bundle;
  record.nativeExecuted = true;
  run = await runNative(box, bundle.binary);
  record.run = run;
  const after = guard();
  const authAfter = authorization();
  const noUnexpectedWrites = inventory(box.workspace).length === 0 && inventory(box.profile).length === 0
    && inventory(box.bin).length === 0;
  const inputsUnchanged = unchanged(before, after) && copiedUnchanged(bundle)
    && authBefore.sha256 === authAfter.sha256 && authBefore.freeze.sha256 === authAfter.freeze.sha256;
  record.after = after; record.authAfter = authAfter;
  record.noUnexpectedWrites = noUnexpectedWrites;
  record.inputsUnchanged = inputsUnchanged;
  record.result = classify(run, expected, inputsUnchanged);
  if (record.result.code === 0 && !noUnexpectedWrites) {
    record.result = { code: 1, reason: 'public-dry-run-wrote-unexpected-workspace-or-profile-state' };
  }
} catch (error) {
  record.error = error.stack;
  record.result = { code: 2, reason: 'input-or-infrastructure-failure' };
} finally {
  if (box) {
    record.cleanup = dispose(box, run);
    if (!record.cleanup.removed) record.result = { code: 2, reason: 'unproved-cleanup-owned-residue-retained' };
  }
}
const file = path.join(root, '.aios/planning/go-native', `team-native-public-native-${randomUUID()}.json`);
try { fs.writeFileSync(file, `${JSON.stringify(record, null, 2)}\n`, { flag: 'wx' }); }
catch (error) {
  record.result = { code: 2, reason: 'raw-evidence-write-failed' };
  process.stderr.write(`${error.message}\n`);
}
process.stdout.write(`${canonical({ code: record.result.code, reason: record.result.reason, raw: file,
  nativeExecuted: record.nativeExecuted, cleanup: record.cleanup, receiptRef: null })}\n`);
process.exitCode = record.result.code;
