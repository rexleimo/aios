import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { ensureHook } from '../../../lib/environment/aios-init/hooks.mjs';
import { parseJsoncValue } from '../../../lib/environment/fs/jsonc.mjs';

test('ensureHook preserves JSONC comments, key order, and untouched bytes in Claude settings', () => {
  const workspaceRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-init-jsonc-claude-'));
  const hookPath = path.join(workspaceRoot, '.claude', 'settings.local.json');
  const original = [
    '// user comment: keep me',
    '{',
    '  "permissions": { "allow": ["Bash(ls)"] },',
    '  /* block comment */',
    '  "model": "opus",',
    '  "hooks": {',
    '    "Stop": [',
    '      {',
    '        "matcher": "",',
    '        "hooks": [',
    '          { "type": "command", "command": "echo user-hook" }',
    '        ]',
    '      },',
    '    ]',
    '  },',
    '  "env": { "FOO": "bar" }',
    '}',
    '',
  ].join('\n');
  fs.mkdirSync(path.dirname(hookPath), { recursive: true });
  fs.writeFileSync(hookPath, original, 'utf8');

  const first = ensureHook(workspaceRoot, 'claude', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  assert.equal(first.action, 'added');
  const firstBytes = fs.readFileSync(hookPath, 'utf8');
  assert.ok(firstBytes.includes('// user comment: keep me'));
  assert.ok(firstBytes.includes('/* block comment */'));
  assert.ok(firstBytes.includes('"command": "echo user-hook"'));
  assert.ok(firstBytes.includes('{ "FOO": "bar" }'));
  const parsed = parseJsoncValue(firstBytes);
  assert.deepEqual(Object.keys(parsed), ['permissions', 'model', 'hooks', 'env']);
  assert.equal(parsed.hooks.Stop.length, 2);
  assert.equal(parsed.hooks.PreToolUse.length, 1);
  assert.equal(parsed.hooks.PostToolUse.length, 1);
  assert.ok(firstBytes.indexOf('// user comment: keep me') < firstBytes.indexOf('"permissions"'));
  assert.ok(firstBytes.indexOf('"permissions"') < firstBytes.indexOf('"model"'));
  assert.ok(firstBytes.indexOf('"model"') < firstBytes.indexOf('"hooks"'));
  assert.ok(firstBytes.indexOf('"hooks"') < firstBytes.indexOf('"env"'));

  const second = ensureHook(workspaceRoot, 'claude', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  assert.equal(second.action, 'skip');
  assert.equal(fs.readFileSync(hookPath, 'utf8'), firstBytes);
  fs.rmSync(workspaceRoot, { recursive: true, force: true });
});

test('ensureHook replaces wrong-typed hooks and event values without duplicate keys', () => {
  const workspaceRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-init-jsonc-wrongtype-'));
  const hookPath = path.join(workspaceRoot, '.claude', 'settings.local.json');
  fs.mkdirSync(path.dirname(hookPath), { recursive: true });
  fs.writeFileSync(hookPath, '{\n  "hooks": null,\n  "model": "opus"\n}\n', 'utf8');
  const first = ensureHook(workspaceRoot, 'claude', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  assert.equal(first.action, 'added');
  const firstBytes = fs.readFileSync(hookPath, 'utf8');
  assert.equal((firstBytes.match(/"hooks":\s*\{/gu) || []).length, 1);
  assert.equal(parseJsoncValue(firstBytes).hooks.Stop.length, 1);
  const second = ensureHook(workspaceRoot, 'claude', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  assert.equal(second.action, 'skip');
  assert.equal(fs.readFileSync(hookPath, 'utf8'), firstBytes);

  const eventPath = path.join(workspaceRoot, '.gemini', 'settings.json');
  fs.mkdirSync(path.dirname(eventPath), { recursive: true });
  fs.writeFileSync(eventPath, '{\n  "hooks": { "Stop": null }\n}\n', 'utf8');
  ensureHook(workspaceRoot, 'gemini', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  const eventBytes = fs.readFileSync(eventPath, 'utf8');
  assert.equal((eventBytes.match(/"Stop"\s*:/gu) || []).length, 1);
  assert.equal(parseJsoncValue(eventBytes).hooks.Stop.length, 1);
  const eventSecond = ensureHook(workspaceRoot, 'gemini', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  assert.equal(eventSecond.action, 'skip');
  assert.equal(fs.readFileSync(eventPath, 'utf8'), eventBytes);
  fs.rmSync(workspaceRoot, { recursive: true, force: true });
});

test('parseJsoncValue rejects empty and comment-only files', () => {
  assert.throws(() => parseJsoncValue('   \n'));
  assert.throws(() => parseJsoncValue('// comment only\n'));
});

test('ensureHook preserves JSONC comments and key order in Gemini settings and is idempotent', () => {
  const workspaceRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-init-jsonc-gemini-'));
  const settingsPath = path.join(workspaceRoot, '.gemini', 'settings.json');
  const original = [
    '{',
    '  // gemini user setting',
    '  "theme": "dark",',
    '  "hooks": {},',
    '  "contextFileName": "GEMINI.md"',
    '}',
    '',
  ].join('\n');
  fs.mkdirSync(path.dirname(settingsPath), { recursive: true });
  fs.writeFileSync(settingsPath, original, 'utf8');

  const first = ensureHook(workspaceRoot, 'gemini', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  assert.equal(first.action, 'added');
  const firstBytes = fs.readFileSync(settingsPath, 'utf8');
  assert.ok(firstBytes.includes('// gemini user setting'));
  const parsed = parseJsoncValue(firstBytes);
  assert.deepEqual(Object.keys(parsed), ['theme', 'hooks', 'contextFileName']);
  assert.equal(parsed.hooks.Stop[0].command.includes('ctx-agent.mjs'), true);

  const second = ensureHook(workspaceRoot, 'gemini', { env: { AIOS_ROOT_DIR: '/opt/aios-runtime' } });
  assert.equal(second.action, 'skip');
  assert.equal(fs.readFileSync(settingsPath, 'utf8'), firstBytes);
  fs.rmSync(workspaceRoot, { recursive: true, force: true });
});
