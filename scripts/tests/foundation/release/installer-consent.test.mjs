import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import test from 'node:test';

test('release installers install the runtime and detect clients without projecting skills', async () => {
  const root = process.cwd();
  const [bashInstaller, powershellInstaller] = await Promise.all([
    readFile(path.join(root, 'scripts', 'aios-install.sh'), 'utf8'),
    readFile(path.join(root, 'scripts', 'aios-install.ps1'), 'utf8'),
  ]);

  for (const installer of [bashInstaller, powershellInstaller]) {
    assert.match(installer, /detect-agents\.mjs/u);
    assert.doesNotMatch(installer, /reconcile-rex-workflow-surface\.mjs/u);
    assert.doesNotMatch(installer, /install-rex-client-projections\.mjs/u);
    assert.doesNotMatch(installer, /--client all --scope global/u);
    assert.doesNotMatch(installer, /install-contextdb-shell\.(?:sh|ps1)/u);
    assert.doesNotMatch(installer, /install-privacy-guard\.(?:sh|ps1)/u);
    assert.match(installer, /setup --components shell --dry-run/u);
    assert.match(installer, /setup --components shell --yes/u);
  }
});
