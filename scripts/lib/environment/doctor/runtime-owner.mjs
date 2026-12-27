import os from 'node:os';
import path from 'node:path';
import { copyFileSync, existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';

function isFile(entry) {
  try { return entry.isFile(); } catch { return false; }
}

function backup(filename, stamp) {
  const target = `${filename}.bak-doctor-${stamp}`;
  copyFileSync(filename, target);
  return target;
}

function canonicalizeShim(text, rootDir) {
  const windowsRoot = rootDir.replaceAll('\\', '\\\\');
  const slashRoot = rootDir.replaceAll('\\', '/');
  return String(text)
    .replace(/C:\\Users\\[^\r\n"]+?\\\.rexcil\\aios/giu, windowsRoot)
    .replace(/C:\/Users\/[^\r\n"]+?\/\.rexcil\/aios/giu, slashRoot);
}

function normalizeHookCommand(command) {
  return typeof command === 'string' && (
    command.includes('client-hook codex')
    || command.includes('plan hook-user-prompt --client codex')
  );
}

export function inspectRuntimeOwner({
  rootDir,
  homeDir = os.homedir(),
  fix = false,
  dryRun = false,
  io = console,
} = {}) {
  const canonicalRoot = path.resolve(rootDir || '');
  const issues = [];
  const changed = [];
  const stamp = new Date().toISOString().replace(/[-:TZ.]/gu, '').slice(0, 14);

  const shimDir = path.join(homeDir, '.aios', 'bin');
  if (existsSync(shimDir)) {
    for (const entry of readdirSync(shimDir, { withFileTypes: true })) {
      if (!isFile(entry) || !entry.name.endsWith('.cmd')) continue;
      const filename = path.join(shimDir, entry.name);
      const before = readFileSync(filename, 'utf8');
      if (!/\\.rexcil[\\/]aios/iu.test(before)) continue;
      issues.push(`stale AIOS shim: ${filename}`);
      if (!fix || dryRun) continue;
      backup(filename, stamp);
      writeFileSync(filename, canonicalizeShim(before, canonicalRoot), 'utf8');
      changed.push(filename);
    }
  }

  const hooksPath = path.join(homeDir, '.codex', 'hooks.json');
  if (existsSync(hooksPath)) {
    try {
      const before = readFileSync(hooksPath, 'utf8');
      const parsed = JSON.parse(before);
      const groups = parsed?.hooks?.UserPromptSubmit;
      if (Array.isArray(groups)) {
        const managed = groups.filter((group) => normalizeHookCommand(group?.hooks?.[0]?.command));
        const canonical = managed.find((group) => String(group.hooks[0].command).includes(canonicalRoot));
        if (managed.length > 1 || managed.some((group) => !String(group.hooks[0].command).includes(canonicalRoot))) {
          issues.push(`stale or duplicate Codex UserPromptSubmit hooks: ${hooksPath}`);
          if (fix && !dryRun) {
            const next = { ...parsed, hooks: { ...parsed.hooks, UserPromptSubmit: [
              ...groups.filter((group) => !normalizeHookCommand(group?.hooks?.[0]?.command)),
              ...(canonical ? [canonical] : managed.length ? [managed[managed.length - 1]] : []),
            ] } };
            backup(hooksPath, stamp);
            writeFileSync(hooksPath, `${JSON.stringify(next, null, 2)}\n`, 'utf8');
            changed.push(hooksPath);
          }
        }
      }
    } catch (error) {
      issues.push(`invalid Codex hooks JSON: ${hooksPath} (${error.message})`);
    }
  }

  if (issues.length && io?.log) io.log(`[runtime-owner] ${issues.length} issue(s); fixed=${changed.length}`);
  return { ok: issues.length === 0 || (fix && !dryRun && changed.length === issues.length), issues, changed };
}
