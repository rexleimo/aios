import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { cp, readFile } from 'node:fs/promises';
import path from 'node:path';
import { existsSync } from 'node:fs';
import { copyReleaseOwner, declareFixtureDistribution, seedNativeArtifacts, writeFile as writeFixtureFile } from './native-distribution.mjs';

export { writeFixtureFile };

export function resolveBash() {
  if (process.platform === 'win32') {
    const located = spawnSync('where.exe', ['git'], { encoding: 'utf8', windowsHide: true, timeout: 10000 });
    for (const gitPath of (located.stdout || '').split(/\r?\n/u).filter(Boolean)) {
      const bash = path.resolve(path.dirname(gitPath), '../bin/bash.exe');
      if (existsSync(bash)) return bash;
    }
  }
  return 'bash';
}

function git(root, args) {
  const result = spawnSync('git', args, { cwd: root, encoding: 'utf8', windowsHide: true, timeout: 15000 });
  assert.equal(result.status, 0, result.stderr || result.stdout);
}

export async function seedFixtureRepo(rootDir, {
  checkSkillsSyncScript = 'process.exit(0);\n',
  checkNativeSyncScript = 'process.exit(0);\n',
} = {}) {
  const workspaceRoot = process.cwd();
  await writeFixtureFile(rootDir, 'AGENTS.md', '# fixture\n');
  await writeFixtureFile(rootDir, 'CHANGELOG.md', '## [1.2.3] - 2026-03-17\n');
  await writeFixtureFile(rootDir, 'VERSION', '1.2.3\n');
  await writeFixtureFile(rootDir, 'package.json', '{"name":"fixture-aios","type":"module","scripts":{"test:scripts":"node -e \\\"process.exit(0)\\\""}}\n');
  await writeFixtureFile(rootDir, 'package-lock.json', '{"name":"fixture-aios","lockfileVersion":3,"packages":{}}\n');
  await writeFixtureFile(rootDir, 'rex-harness/package.json', '{"name":"@rexleimo/rex-harness","version":"0.4.2"}\n');
  await writeFixtureFile(rootDir, 'rex-harness/src/index.mjs', 'export const fixtureRex = true;\n');
  await writeFixtureFile(rootDir, 'rex-harness/bin/rex-harness.mjs', '#!/usr/bin/env node\n');
  await writeFixtureFile(rootDir, 'rex-harness/skill-sources/rex-workflow/SKILL.md', '# rex workflow fixture\n');
  await writeFixtureFile(rootDir, 'README.md', '# README\n');
  await writeFixtureFile(rootDir, 'README-zh.md', '# README-ZH\n');
  await writeFixtureFile(rootDir, 'skills-lock.json', '{}\n');
  await writeFixtureFile(rootDir, 'config/skills-sync-manifest.json', '{"schemaVersion":1,"generatedRoots":{"codex":".codex/skills","claude":".claude/skills"},"skills":[],"legacyUnmanaged":[],"legacyReplaceable":[]}\n');
  await writeFixtureFile(rootDir, 'config/native-sync-manifest.json', '{"schemaVersion":1,"managedBy":"aios","markers":{"markdownBegin":"<!-- AIOS NATIVE BEGIN -->","markdownEnd":"<!-- AIOS NATIVE END -->"},"clients":{"codex":{"tier":"deep","metadataRoot":".codex","outputs":["AGENTS.md",".codex/agents",".codex/skills"]},"claude":{"tier":"deep","metadataRoot":".claude","outputs":["CLAUDE.md",".claude/settings.local.json",".claude/agents",".claude/skills"]},"gemini":{"tier":"compatibility","metadataRoot":".gemini","outputs":["GEMINI.md",".gemini/skills"]},"opencode":{"tier":"compatibility","metadataRoot":".opencode","outputs":["AGENTS.md",".opencode/skills"]}}}\n');
  await writeFixtureFile(rootDir, 'mcp-server/package.json', '{"name":"fixture-mcp","scripts":{"typecheck":"node -e \\\"process.exit(0)\\\"","test":"node -e \\\"process.exit(0)\\\"","build":"node -e \\\"process.exit(0)\\\""}}\n');
  await writeFixtureFile(rootDir, 'mcp-server/dist/generated.js', 'export const generated = true;\n');
  await writeFixtureFile(rootDir, 'packages/debug-hub/package.json', '{"name":"fixture-debug-hub","version":"0.3.0","private":true,"scripts":{"build":"node -e \\\"process.exit(0)\\\""}}\n');
  await writeFixtureFile(rootDir, 'packages/debug-hub/dist/cli.js', '#!/usr/bin/env node\n');
  await writeFixtureFile(rootDir, 'packages/debug-hub/dist/server.js', 'export const server = true;\n');
  await writeFixtureFile(rootDir, 'packages/debug-hub/dist/ui.html', '<!doctype html>\n');
  await writeFixtureFile(rootDir, 'apps/shell/README.md', '# Console fixture\n');
  await writeFixtureFile(rootDir, 'apps/shell/ui/package.json', '{"name":"fixture-shell-ui","private":true,"scripts":{"build":"node -e \\\"process.exit(0)\\\""}}\n');
  await writeFixtureFile(rootDir, 'apps/shell/ui/package-lock.json', '{"name":"fixture-shell-ui","lockfileVersion":3,"packages":{}}\n');
  await writeFixtureFile(rootDir, 'apps/shell/ui/src/app/page.tsx', 'export default function Page() { return null; }\n');
  await writeFixtureFile(rootDir, 'apps/shell/ui/.next/BUILD_ID', 'stale-fixture-build\n');
  await writeFixtureFile(rootDir, 'apps/shell/ui/tsconfig.tsbuildinfo', '{}\n');
  await writeFixtureFile(rootDir, 'skill-sources/sample-skill/SKILL.md', '# canonical\n');
  await writeFixtureFile(rootDir, 'client-sources/native-base/gemini/project/AIOS.md', '# native gemini\n');
  await writeFixtureFile(rootDir, 'scripts/lib/tooling/components/superpowers/legacy.mjs', 'export const legacy = true;\n');
  await cp(path.join(workspaceRoot, 'agent-sources'), path.join(rootDir, 'agent-sources'), { recursive: true });
  for (const [relative, content] of [
    ['.codex/skills/sample-skill/SKILL.md', '# codex\n'], ['.codex/agents/rex.toml', '# codex agent\n'],
    ['.claude/skills/sample-skill/SKILL.md', '# claude\n'], ['.claude/agents/rex.md', '# claude agent\n'],
    ['.agents/skills/sample-skill/SKILL.md', '# agents\n'],
  ]) await writeFixtureFile(rootDir, relative, content);
  for (const relative of [
    'scripts/package-release.sh', 'scripts/package-release.ps1', 'scripts/write-release-archive.mjs', 'scripts/release-preflight.sh', 'scripts/release-preflight.ps1',
    'scripts/release-stable.sh', 'scripts/release-stable.ps1', 'scripts/materialize-release-local-outputs.mjs',
    'scripts/generate-orchestrator-agents.mjs', 'scripts/run-debug-hub.mjs', 'scripts/reconcile-rex-workflow-surface.mjs',
    'scripts/install-rex-client-projections.mjs', 'scripts/lib/tooling/skills/frontmatter.mjs',
    'scripts/lib/foundation/agents/source-tree.mjs', 'scripts/lib/foundation/agents/compat-export.mjs',
    'scripts/lib/foundation/agents/sync.mjs', 'scripts/lib/foundation/agents/emitters/shared.mjs',
    'scripts/lib/foundation/agents/emitters/codex.mjs', 'scripts/lib/foundation/agents/emitters/claude.mjs',
    'scripts/lib/foundation/agents/emitters/opencode.mjs', 'scripts/lib/foundation/agents/emitters/grok.mjs',
    'scripts/lib/execution/harness/team/orchestrator-agents.mjs', 'scripts/lib/tooling/specs/orchestrator/orchestrator-agents.json',
  ]) await writeFixtureFile(rootDir, relative, await readFile(path.join(workspaceRoot, relative), 'utf8'));
  await writeFixtureFile(rootDir, 'scripts/aios-install.sh', '#!/usr/bin/env bash\n');
  await writeFixtureFile(rootDir, 'scripts/aios-install.ps1', "Write-Host 'fixture'\n");
  await writeFixtureFile(rootDir, 'scripts/check-skills-sync.mjs', checkSkillsSyncScript);
  await writeFixtureFile(rootDir, 'scripts/check-native-sync.mjs', checkNativeSyncScript);
  await writeFixtureFile(rootDir, 'scripts/aios.mjs', `
if (process.argv.slice(2).join(' ') !== 'skill verify-training --changed --base v1.2.2 --json') {
  process.exit(2);
}
process.stdout.write('{"status":"verified"}\\n');
`);
  await writeFixtureFile(rootDir, 'scripts/sync-native.mjs', "console.log('[ok] native sync');\n");
  for (const relative of ['scripts/lib/environment/fs', 'scripts/lib/foundation/clients', 'src/shared']) {
    await cp(path.join(workspaceRoot, relative), path.join(rootDir, relative), { recursive: true });
  }
  copyReleaseOwner(rootDir);
  declareFixtureDistribution(rootDir, seedNativeArtifacts(rootDir));
  await writeFixtureFile(rootDir, '.gitignore', 'dist/native/\n');
  git(rootDir, ['init']);
  git(rootDir, ['config', 'user.email', 'fixture@example.com']);
  git(rootDir, ['config', 'user.name', 'Fixture']);
  git(rootDir, ['add', '-A']);
  git(rootDir, ['commit', '-m', 'fixture']);
  git(rootDir, ['commit', '--allow-empty', '-m', 'release base']);
  git(rootDir, ['tag', 'v1.2.2', 'HEAD^']);
}
