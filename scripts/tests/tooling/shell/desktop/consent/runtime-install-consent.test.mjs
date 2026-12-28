import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { ACTIONS, buildActionArgv } from '../../../../../../apps/shell/ui/src/lib/actions.mjs';
import { runSetup } from '../../../../../../scripts/lib/execution/lifecycle/setup/setup.mjs';
import { runUpdate } from '../../../../../../scripts/lib/execution/lifecycle/setup/update.mjs';
import { runInternal } from '../../../../../../scripts/lib/tooling/cli/dispatch/internal.mjs';

test('shell setup refuses writes without explicit confirmation before invoking installers', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-runtime-consent-'));
  let shellCalls = 0;
  let privacyCalls = 0;
  try {
    await assert.rejects(
      runSetup({ components: ['shell'], skipDoctor: true }, {
        rootDir,
        projectRoot: rootDir,
        deps: {
          installContextDbShell: async () => { shellCalls += 1; },
          installPrivacyGuard: async () => { privacyCalls += 1; },
        },
      }),
      /confirmation-required/u,
    );
    assert.equal(shellCalls, 0);
    assert.equal(privacyCalls, 0);
  } finally {
    await rm(rootDir, { recursive: true, force: true });
  }
});

test('shell update refuses writes without explicit confirmation before invoking installers', async () => {
  let shellCalls = 0;
  let privacyCalls = 0;
  await assert.rejects(
    runUpdate({ components: ['shell'], skipDoctor: true }, {
      rootDir: '/repo',
      projectRoot: '/repo',
      deps: {
        installContextDbShell: async () => { shellCalls += 1; },
        installPrivacyGuard: async () => { privacyCalls += 1; },
      },
    }),
    /confirmation-required/u,
  );
  assert.equal(shellCalls, 0);
  assert.equal(privacyCalls, 0);
});

test('direct internal shell and privacy installers also require explicit confirmation', async () => {
  await assert.rejects(
    runInternal({ target: 'shell', action: 'install' }, { rootDir: '/repo', projectRoot: '/repo' }),
    /confirmation-required/u,
  );
  await assert.rejects(
    runInternal({ target: 'privacy', action: 'install' }, { rootDir: '/repo', projectRoot: '/repo' }),
    /confirmation-required/u,
  );
});

test('runtime actions are fixed shell previews and confirmed applies', () => {
  assert.equal(ACTIONS['runtime.setup.preview']?.needsClient, false);
  assert.equal(ACTIONS['runtime.setup.apply']?.confirm, true);
  const preview = buildActionArgv('runtime.setup.preview', { cli: '/repo/scripts/aios.mjs' });
  const apply = buildActionArgv('runtime.setup.apply', { cli: '/repo/scripts/aios.mjs' });
  assert.deepEqual(preview, ['/repo/scripts/aios.mjs', 'setup', '--dry-run', '--components', 'shell', '--skip-doctor']);
  assert.deepEqual(apply, ['/repo/scripts/aios.mjs', 'setup', '--components', 'shell', '--skip-doctor', '--yes']);
});

test('one-liner installers leave shell runtime and privacy guard for explicit setup', async () => {
  const root = process.cwd();
  const [bash, powershell] = await Promise.all([
    readFile(path.join(root, 'scripts', 'aios-install.sh'), 'utf8'),
    readFile(path.join(root, 'scripts', 'aios-install.ps1'), 'utf8'),
  ]);
  for (const installer of [bash, powershell]) {
    assert.doesNotMatch(installer, /install-contextdb-shell\.(?:sh|ps1)/u);
    assert.doesNotMatch(installer, /install-privacy-guard\.(?:sh|ps1)/u);
    assert.match(installer, /detect-agents\.mjs/u);
  }
});
