import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {test} from 'node:test';
import {cachedArchive, defaultCacheDirectory, sha256} from './archive.mjs';
import {distribution, inspectICU, prepareICU} from './prepare.mjs';
import {buildICUFromSource} from './build-source.mjs';

test('official bundle preparation verifies payloads, caches and rejects corruption', async t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-icu-prepare-'));
  t.after(() => fs.rmSync(root, {recursive:true, force:true}));
  const platform = process.platform;
  const arch = process.arch;
  const pin = distribution.targets[`${platform}-${arch}`];
  assert(pin, 'test must run on a supported official target');
  const cacheDirectory = process.env.AIOS_ICU_ARCHIVE_CACHE || defaultCacheDirectory;
  const archive = await cachedArchive(pin, cacheDirectory);
  const options = {platform, arch, cacheDirectory, outputDirectory:path.join(root, '用户 资料')};
  const directory = await prepareICU(options);
  assert.equal(directory, path.join(options.outputDirectory, `${platform}-${arch}`));
  const descriptor = inspectICU(directory, options);
  assert.equal(descriptor.icu, '78.3.0.0');
  assert.equal(descriptor.unicode, '17.0.0.0');
  for (const [role, file] of Object.entries(pin.files)) {
    assert.equal(sha256(fs.readFileSync(path.join(directory, file.name))), file.sha256, role);
  }
  const previousFetch = globalThis.fetch;
  globalThis.fetch = () => { throw new Error('network must not run for verified cached payload'); };
  try {
    assert.equal(await prepareICU(options), directory);
    const second = {...options, outputDirectory:path.join(root, 'second')};
    assert.equal(await prepareICU(second), path.join(second.outputDirectory, `${platform}-${arch}`));
  } finally { globalThis.fetch = previousFetch; }
  fs.writeFileSync(path.join(directory, pin.files.data.name), 'corrupt data');
  await assert.rejects(prepareICU(options), /SHA-256 mismatch/);
  const corruptCache = path.join(root, 'corrupt-cache');
  fs.mkdirSync(corruptCache);
  fs.copyFileSync(archive, path.join(corruptCache, path.basename(archive)));
  fs.writeFileSync(path.join(corruptCache, path.basename(archive)), 'corrupt archive');
  await assert.rejects(prepareICU({...options, outputDirectory:path.join(root, 'corrupt-output'), cacheDirectory:corruptCache}), /SHA-256 mismatch/);
  await assert.rejects(prepareICU({...options, platform:'darwin', arch:'arm64'}), /pinned source/);
  assert.equal(fs.existsSync(path.join(options.outputDirectory, 'darwin-arm64')), false);
  await assert.rejects(buildICUFromSource({...options, platform:process.platform === 'linux' ? 'darwin' : 'linux'}), /native Linux\/macOS/);
});
