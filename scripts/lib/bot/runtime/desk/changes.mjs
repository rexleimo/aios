import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { safeFile } from '../clients.mjs';

const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const fail = message => { throw Object.assign(new Error(message), { status: 409 }); };
export const digest = task => task.proposals?.length ? hash(JSON.stringify(task.proposals)) : '';

function checked(root, name) {
  if (/^(?:con|prn|aux|nul|com\d|lpt\d)(?:\.|$)/i.test(path.basename(name)) ||
    /(?:^|\/)(?:node_modules|credentials?|secrets?|id_rsa|id_ed25519)(?:[./]|$)|\.(?:pem|key|pfx|p12)$/i.test(name)) fail('private-file');
  return safeFile(root, name);
}

function read(file) {
  const stat = fs.lstatSync(file, { throwIfNoEntry: false });
  if (!stat) return null;
  if (!stat.isFile() || stat.nlink !== 1 || stat.size > 128000) fail('invalid-file');
  const bytes = fs.readFileSync(file);
  if (bytes.includes(0)) fail('binary-file');
  new TextDecoder('utf8', { fatal:true }).decode(bytes);
  return bytes;
}

export function projectFiles(root, query) {
  const result = spawnSync('git', ['-c','core.fsmonitor=false','ls-files','-z','--cached','--others','--exclude-standard'],
    { cwd:root, encoding:'utf8', windowsHide:true, timeout:8000, maxBuffer:8*1024*1024 });
  if (result.status !== 0) fail('git-project-required');
  const needle = String(query || '').toLowerCase();
  const files = [];
  for (const file of result.stdout.split('\0')) {
    if (!file || !file.toLowerCase().includes(needle)) continue;
    try {
      const stat = fs.statSync(checked(root, file));
      if (stat.isFile() && stat.size <= 64000) files.push(file);
    } catch { /* excluded file */ }
    if (files.length >= 80) break;
  }
  return files;
}

// Only the files explicitly attached by the user may enter a model request.
export function inputFiles(root, names) {
  if (!Array.isArray(names) || names.length > 8) fail('invalid-file-list');
  return names.map(name => {
    if (typeof name !== 'string') fail('invalid-file');
    const bytes = read(checked(root,name));
    if (!bytes || bytes.length > 64000) fail('invalid-input-file');
    return { path:name, content:bytes.toString('utf8') };
  });
}

export function prepareInputs(task, root) {
  for (const file of inputFiles(root,task.files)) {
    const dst = checked(task.workspace,file.path);
    fs.mkdirSync(path.dirname(dst),{recursive:true});
    fs.writeFileSync(dst,file.content);
  }
}

function unified(name, before, after) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(),'aios-diff-'));
  try {
    fs.writeFileSync(path.join(dir,'base'),before ?? '');
    fs.writeFileSync(path.join(dir,'result'),after);
    const r = spawnSync('git', ['-c','core.autocrlf=false','diff','--no-color','--no-index','--no-textconv','--no-ext-diff','--','base','result'],
      { cwd:dir, windowsHide:true, encoding:'utf8',timeout:8000 });
    if (r.status !== 0 && r.status !== 1) fail('diff-unavailable');
    const patch = r.stdout.split('\n').slice(4).join('\n');
    return ['--- '+(before ? 'a/'+name : '/dev/null'), '+++ b/'+name, patch].join('\n');
  } finally {
    fs.rmSync(dir,{recursive:true,force:true});
  }
}

export function proposal(task, name, content) {
  if (typeof content !== 'string' || Buffer.byteLength(content) > 128000 || content.includes('\0')) fail('invalid-content');
  const target = checked(task.workspace,name);
  const before = read(target);
  if (before && !task.files.includes(name)) fail('undeclared-file-change');
  if (task.proposals?.some(p=>p.name.toLowerCase()===name.toLowerCase())) fail('duplicate-file-change');
  const after = Buffer.from(content);
  if (before?.equals(after)) return null;
  return { name, before:before ? hash(before) : null, after:hash(after), diff:unified(name,before,after) };
}

export function applyChanges(task, root, expected) {
  if (!task || task.status !== 'completed' || task.appliedAt || !expected || expected !== digest(task)
    || ['failed','pending','executing','denied'].includes(task.check?.status)) fail('review-required');
  const writes = task.proposals.map(change => {
    const file = checked(root,change.name);
    const before = read(file);
    const after = read(checked(task.workspace,change.name));
    if (!after || hash(after) !== change.after) fail('proposal-changed');
    if ((before ? hash(before) : null) !== change.before) fail('project-file-changed');
    return { file, before, after };
  });
  const applied = [];
  try {
    for (const write of writes) {
      const {file,before,after} = write;
      fs.mkdirSync(path.dirname(file),{recursive:true});
      if (before && !read(file)?.equals(before)) fail('project-file-changed');
      fs.writeFileSync(file,after,{flag:before?'w':'wx'});
      applied.push(write);
    }
  } catch (error) {
    for (const {file,before,after} of applied.reverse()) {
      if (read(file)?.equals(after)) {
        if (before) fs.writeFileSync(file,before);
        else fs.unlinkSync(file);
      }
    }
    fail(error.status ? error.message : 'apply-failed');
  }
  task.appliedAt = new Date().toISOString();
  task.updatedAt = task.appliedAt;
}
