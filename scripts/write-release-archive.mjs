#!/usr/bin/env node
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { inspectNativeDistribution } from './lib/foundation/platform/native-runtime.mjs';
import { verifyReleaseArchive, writeReleaseZipModes } from './lib/execution/lifecycle/release/release-archive.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

function writeArchive(treeRoot, output, format) {
  if (!['tar.gz', 'zip'].includes(format)) throw new Error('Release archive format must be tar.gz or zip');
  if (path.basename(treeRoot) !== 'aios') throw new Error('Release archive tree must use the aios prefix');
  const { artifacts } = inspectNativeDistribution(treeRoot);
  const executable = new Set();
  for (const [, artifact] of artifacts) {
    if (artifact.platform !== 'win32') executable.add(path.relative(path.dirname(treeRoot), artifact.binary).replaceAll('\\', '/'));
  }
  const cleanEnv = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.toUpperCase().startsWith('GIT_')));
  const original = spawnSync('git', ['-C', root, 'ls-tree', '-r', '-z', 'HEAD'], { env: cleanEnv, encoding: 'utf8', windowsHide: true, timeout: 15000 });
  if (original.status === 0) for (const entry of original.stdout.split('\0')) {
    if (entry.startsWith('100755 ')) executable.add('aios/' + entry.slice(entry.indexOf('\t') + 1));
  }
  const temporary = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-release-archive-'));
  let env = cleanEnv;
  const git = (args, input) => {
    const result = spawnSync('git', ['-c', 'core.autocrlf=false', '-c', 'core.safecrlf=false', '-c', 'core.attributesFile=', '-c', 'tar.umask=0022', ...args], {
      cwd: path.dirname(treeRoot), env, input, encoding: 'utf8', windowsHide: true, timeout: 45000, maxBuffer: 32 * 1024 * 1024,
    });
    if (result.error || result.status !== 0) throw new Error('Release archive Git operation failed: ' + (result.error?.message || result.stderr));
    return result.stdout;
  };
  try {
    const directory = path.join(temporary, 'repository.git');
    git(['init', '--quiet', '--bare', '--object-format=sha1', directory]);
    // 中文注释：info/attributes 优先于每层 .gitattributes，禁止归档阶段再删改已验证字节。
    fs.writeFileSync(path.join(directory, 'info/attributes'), '* -export-ignore -export-subst\n');
    env = { ...cleanEnv, GIT_DIR: directory, GIT_WORK_TREE: path.dirname(treeRoot), GIT_INDEX_FILE: path.join(temporary, 'archive.index') };
    git(['add', '--force', '--all', '--', 'aios']);
    const entries = git(['ls-files', '--stage', '-z']).split('\0').filter(Boolean);
    const modes = [], inventory = [];
    for (const entry of entries) {
      const [metadata, relative] = entry.split('\t');
      const [mode, oid] = metadata.split(' ');
      const filename = path.join(path.dirname(treeRoot), relative);
      const bytes = mode === '120000' ? Buffer.from(fs.readlinkSync(filename)) : fs.readFileSync(filename);
      const actual = createHash('sha1').update('blob ' + bytes.length + '\0').update(bytes).digest('hex');
      // 中文注释：Git 的属性过滤不得悄悄改变已物化源码或已签名原生产物的字节。
      if (actual !== oid) throw new Error('Release archive Git filtering changed payload bytes: ' + relative);
      const finalMode = mode !== '120000' && executable.has(relative) ? '100755' : mode;
      if (finalMode !== mode) modes.push(finalMode + ' ' + oid + '\t' + relative + '\0');
      inventory.push({ name: relative, mode: finalMode, type: mode === '120000' ? 'symlink' : 'file', data: bytes });
    }
    // 中文注释：NTFS 不保存 Unix 执行位，显式把受版本管理及目标原生入口的模式写入临时索引。
    if (modes.length) git(['update-index', '-z', '--index-info'], modes.join(''));
    const tree = git(['write-tree']).trim();
    const pending = path.join(temporary, 'pending.' + format);
    git(['archive', '--format=' + format, '--output=' + pending, tree]);
    if (format === 'zip') writeReleaseZipModes(pending, inventory);
    const members = verifyReleaseArchive(pending, format, inventory);
    const extracted = path.join(temporary, 'verified');
    const links = new Set(members.filter(member => member.type === 'symlink').map(member => member.name));
    for (const member of members) {
      for (let parent = path.posix.dirname(member.name); parent !== '.'; parent = path.posix.dirname(parent)) if (links.has(parent)) throw new Error('Release archive payload traverses symlink: ' + member.name);
      if (member.type !== 'file') continue;
      const filename = path.join(extracted, member.name);
      fs.mkdirSync(path.dirname(filename), { recursive: true });
      fs.writeFileSync(filename, member.data);
      fs.chmodSync(filename, member.mode & 0o777);
    }
    inspectNativeDistribution(path.join(extracted, 'aios'));
    for (const source of ['go.mod', 'go.sum', 'build.mjs', 'cmd/aios-native/main.go']) if (!fs.statSync(path.join(extracted, 'aios/packages/aios-native', source)).isFile()) throw new Error('Release archive missing native build source: ' + source);
    fs.mkdirSync(path.dirname(output), { recursive: true });
    // 中文注释：只在全部成员及解包闭包通过后替换 ready 输出；同卷 rename 保持原输出直至提交。
    const publication = fs.mkdtempSync(path.join(path.dirname(output), '.release-archive-'));
    try {
      const ready = path.join(publication, path.basename(output));
      fs.copyFileSync(pending, ready);
      if (!fs.readFileSync(ready).equals(fs.readFileSync(pending))) throw new Error('Release archive publication copy mismatch');
      fs.renameSync(ready, output);
    } finally { fs.rmSync(publication, { recursive: true, force: true }); }
    return { output, format, files: entries.length, executableFiles: modes.length };
  } finally { fs.rmSync(temporary, { recursive: true, force: true }); }
}

try {
  const args = process.argv.slice(2);
  if (args.length !== 6 || args[0] !== '--tree' || args[2] !== '--out' || args[4] !== '--format') throw new Error('Usage: write-release-archive.mjs --tree <aios-directory> --out <archive> --format tar.gz|zip');
  console.log(JSON.stringify({ event: 'release-archive-written', ...writeArchive(path.resolve(args[1]), path.resolve(args[3]), args[5]) }));
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
