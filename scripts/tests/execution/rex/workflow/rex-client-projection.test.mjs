import assert from 'node:assert/strict';
import { cp, mkdtemp, readFile, readdir, rm, symlink } from 'node:fs/promises';
import { spawnSync } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
  installRexClientProjections,
  resolveRexProjectionClients,
} from '../../../../lib/clients/rex-harness/client-projection.mjs';
import {
  installRexClientSkills,
  parseRexClientProjectionArgs,
} from '../../../../install-rex-client-projections.mjs';
import { ALL_CLIENTS, CLIENT_DEFINITIONS } from '../../../../lib/foundation/clients/selection/core/definitions.mjs';

// 期望的客户端与落点全部取自注册表：新增客户端（pi/zcode/workbuddy）时不再写死过期清单，
// 但仍断言「投影覆盖面 == 注册表客户端全集」。
const CLIENT_SKILL_ROOTS = Object.freeze(Object.fromEntries(
  ALL_CLIENTS.map((client) => [client, CLIENT_DEFINITIONS[client].projectSkillRoot]),
));

async function assertDefaultWorkflow(root, client) {
  const workflow = await readFile(path.join(root, 'rex-workflow', 'SKILL.md'), 'utf8');
  assert.match(workflow, /rex-harness CLI/u, `${client} should receive rex-workflow`);
  for (const name of ['rex-planning', 'rex-debug', 'rex-implement', 'rex-tdd', 'rex-code-review']) {
    const content = await readFile(path.join(root, name, 'SKILL.md'), 'utf8');
    assert.ok(content.includes(`name: ${name}`), `${client} missing provider ${name}`);
  }
}

test('Rex projection selection matches every supported AIOS client', () => {
  assert.deepEqual(resolveRexProjectionClients('all'), [...ALL_CLIENTS]);
  assert.deepEqual(resolveRexProjectionClients('grok'), ['grok']);
  // 每个注册客户端都必须有可投影的 skill 落点，否则覆盖面会静默缩小。
  for (const client of ALL_CLIENTS) {
    assert.ok(CLIENT_SKILL_ROOTS[client], `${client} has no projectSkillRoot`);
  }
});

test('Rex projects its workflow entry and providers into every requested native client skill root', async () => {
  const rootDir = path.resolve('.');
  const projectRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-rex-projection-'));
  try {
    const result = await installRexClientProjections({
      rootDir,
      projectRoot,
      client: 'all',
      io: { log: () => {} },
    });

    assert.equal(result.status, 'installed');
    assert.deepEqual(result.clients, Object.keys(CLIENT_SKILL_ROOTS));
    for (const [client, skillRoot] of Object.entries(CLIENT_SKILL_ROOTS)) {
      await assertDefaultWorkflow(path.join(projectRoot, skillRoot), client);
    }
  } finally {
    await rm(projectRoot, { recursive: true, force: true });
  }
});

test('Rex projects to every client global discovery root when global scope is selected', async () => {
  const rootDir = path.resolve('.');
  const fixtureRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-rex-global-projection-'));
  const homeMap = Object.fromEntries(Object.keys(CLIENT_SKILL_ROOTS).map((client) => [
    client,
    path.join(fixtureRoot, `${client}-home`),
  ]));
  try {
    const result = await installRexClientProjections({
      rootDir,
      projectRoot: path.join(fixtureRoot, 'project'),
      client: 'all',
      scope: 'global',
      homeMap,
      io: { log: () => {} },
    });

    assert.equal(result.status, 'installed');
    for (const client of Object.keys(CLIENT_SKILL_ROOTS)) {
      await assertDefaultWorkflow(path.join(homeMap[client], 'skills'), client);
    }
  } finally {
    await rm(fixtureRoot, { recursive: true, force: true });
  }
});

test('AIOS reports identical unmarked Rex projections as adopted changes', async () => {
  const rootDir = path.resolve('.');
  const projectRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-rex-adopt-projection-'));
  const targetRoot = path.join(projectRoot, CLIENT_SKILL_ROOTS.claude);
  try {
    await cp(path.join(rootDir, 'rex-harness', 'skill-sources'), targetRoot, { recursive: true });
    const bundledSkillCount = (await readdir(path.join(rootDir, 'rex-harness', 'skill-sources'), { withFileTypes: true }))
      .filter((entry) => entry.isDirectory()).length;

    const result = await installRexClientProjections({
      rootDir,
      projectRoot,
      client: 'claude',
      io: { log: () => {} },
    });

    assert.equal(result.status, 'installed');
    assert.deepEqual(result.installed, []);
    assert.equal(result.adopted.length, bundledSkillCount);
    assert.deepEqual(result.updated, []);
    assert.deepEqual(result.conflicts, []);
  } finally {
    await rm(projectRoot, { recursive: true, force: true });
  }
});

test('standalone installer entrypoint defaults to an all-client global Rex projection', async () => {
  const calls = [];
  const result = await installRexClientSkills([], {
    installRexClientProjections: async (options) => {
      calls.push(options);
      return { status: 'installed' };
    },
    io: { log: () => {} },
  });

  assert.deepEqual(result, { status: 'installed' });
  assert.deepEqual(calls, [{
    rootDir: path.resolve('.'),
    projectRoot: path.resolve('.'),
    client: 'all',
    scope: 'global',
    io: calls[0].io,
  }]);
});

test('standalone installer entrypoint validates arguments and keeps help side-effect free', async () => {
  assert.deepEqual(parseRexClientProjectionArgs(['--root', '/tmp/aios', '--client', 'grok', '--scope', 'project']), {
    rootDir: path.resolve('/tmp/aios'),
    projectRoot: null,
    client: 'grok',
    scope: 'project',
  });
  // 中文注释：两个根必须能分开——送达漂移只发生在项目仓库，绑死在一起就没法用 CLI 重生别人的投影。
  const twoRoots = parseRexClientProjectionArgs(['--root', '/tmp/aios', '--project-root', '/tmp/work', '--scope', 'project']);
  assert.equal(twoRoots.projectRoot, path.resolve('/tmp/work'));
  const twoRootCalls = [];
  await installRexClientSkills(['--root', '/tmp/aios', '--project-root', '/tmp/work', '--scope', 'project'], {
    installRexClientProjections: async (options) => { twoRootCalls.push(options); return { status: 'installed' }; },
    io: { log: () => {} },
  });
  assert.equal(twoRootCalls[0].rootDir, path.resolve('/tmp/aios'));
  assert.equal(twoRootCalls[0].projectRoot, path.resolve('/tmp/work'));
  assert.equal(parseRexClientProjectionArgs(['--entry-only']).mode, 'entry-only');
  assert.equal(parseRexClientProjectionArgs(['--full']).mode, 'full');
  assert.equal(parseRexClientProjectionArgs(['--auto']).mode, 'auto');
  assert.throws(() => parseRexClientProjectionArgs(['--unknown']), /unknown option: --unknown/u);

  const messages = [];
  const result = await installRexClientSkills(['--help'], {
    installRexClientProjections: () => assert.fail('help must not project skills'),
    io: { log: (message) => messages.push(message) },
  });
  assert.deepEqual(result, { status: 'help' });
  assert.equal(messages.length, 1);
});

test('standalone installer entrypoint runs when invoked through a canonicalized path', async () => {
  const fixtureRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-rex-projection-entrypoint-'));
  const linkPath = path.join(fixtureRoot, 'install-rex-client-projections.mjs');
  try {
    await symlink(path.resolve('scripts/install-rex-client-projections.mjs'), linkPath);
    const result = spawnSync(process.execPath, [linkPath, '--help'], { encoding: 'utf8' });

    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /Usage: node scripts\/install-rex-client-projections\.mjs/u);
  } finally {
    await rm(fixtureRoot, { recursive: true, force: true });
  }
});
