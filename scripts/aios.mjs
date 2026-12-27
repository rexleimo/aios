#!/usr/bin/env node
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { readFileSync } from 'node:fs';

import { tryNativeCliPassthrough } from './lib/tooling/cli/commander/native-passthrough.mjs';
import { isCodemapHookCommand, runCodemapHookGate } from './lib/tooling/components/codemap/lifecycle/hook-gate.mjs';
import { resolveProjectRoot } from './lib/tooling/cli/project-root.mjs';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
/** cwd 只是兜底：AIOS_PROJECT_ROOT 让 wrapper / CI 能显式声明目标项目。 */
const projectRoot = resolveProjectRoot({ env: process.env });

function isUsageError(message) {
  // 中文注释（2026-10-27 P0）：旧正则要求大写 `Unknown option`，而 Commander 发的是小写
  // `unknown option`——于是被拒绝的 flag 会落进“意外错误”分支刷整叠堆栈。
  // 退出码已经是 1，但调用面读到的文本仍是内部故障的的形状。
  return /^(?:error: )?(unknown command|unknown option|missing value|missing argument|missing option|too many arguments|--.+ must|.+. must|requires |invalid usage)/iu.test(message);
}

async function main(argv = process.argv) {
  const args = argv.slice(2);
  if ((!args.length && process.stdin.isTTY && process.stdout.isTTY) || (args.length === 1 && args[0] === 'bot')) {
    const { runApp } = await import('./aios-app.mjs');
    process.env.AIOS_PROJECT_ROOT = projectRoot;
    const app = await runApp({ rootDir });
    process.exitCode = app.exitCode;
    return;
  }
  if (args[0] === 'bot') {
    const { runBot } = await import('./aios-bot.mjs');
    return runBot(args.slice(1));
  }
  if (args.length === 1 && args[0] === 'tui') {
    process.stderr.write('[info] aios tui is retired; opening the AIOS GUI instead.\n');
    process.env.AIOS_PROJECT_ROOT = projectRoot;
    const { runApp } = await import('./aios-app.mjs');
    const app = await runApp({ rootDir });
    process.exitCode = app?.exitCode ?? 0;
    return;
  }
  if (args[0] === 'client-check' && args[1] === 'codex' && args.length === 2) {
    const { checkCodex } = await import('./lib/clients/continuity/codex-check.mjs');
    const result = await checkCodex(projectRoot, readFileSync(0, 'utf8'));
    process.stdout.write(JSON.stringify(result) + '\n');
    if (result.incomplete) process.exitCode = 1;
    return;
  }
  if (args[0] === 'client-hook') {
    const { run } = await import('./lib/clients/continuity/hook.mjs');
    const response = await run(args[1], readFileSync(0, 'utf8'));
    process.stdout.write(JSON.stringify(response) + '\n');
    return;
  }
  let stdinText;
  // UserPromptSubmit 的共同入口：零命令补装 codemap。hook payload 的 cwd 才是
  // 权威工作区；先缓冲 stdin 再原样转给 Go，避免 process.cwd() 不等于工作区时装错项目。
  if (isCodemapHookCommand(args)) {
    stdinText = readFileSync(0, 'utf8');
    let hookProjectRoot = projectRoot;
    try {
      const payload = JSON.parse(stdinText || '{}');
      const candidate = payload.cwd || payload.workspaceRoot;
      if (typeof candidate === 'string' && path.isAbsolute(candidate)) hookProjectRoot = candidate;
    } catch {
      // 非法 payload 由下游 hook 自己按 fail-open 处理。
    }
    runCodemapHookGate({ argv: args, rootDir, projectRoot: hookProjectRoot });
  }

  // Keep the native-Go doctor as the primary owner, but run the lightweight
  // runtime-owner repair before passthrough so stale shims and duplicate Codex
  // hooks cannot survive an otherwise-green doctor run.
  if (args[0] === 'doctor' && (args.includes('--fix') || !args.includes('--json'))) {
    const { inspectRuntimeOwner } = await import('./lib/environment/doctor/runtime-owner.mjs');
    inspectRuntimeOwner({ rootDir, fix: args.includes('--fix'), dryRun: args.includes('--dry-run') });
  }

  // Native-Go-first fast passthrough: avoid loading Commander or Node dispatch
  // modules when a verified `aios-native` binary owns the invoked command.
  const passthrough = await tryNativeCliPassthrough({
    argv: argv.slice(2),
    rootDir,
    projectRoot,
    env: process.env,
    stdinText,
  });
  if (passthrough.handled) {
    process.exitCode = passthrough.exitCode;
    return;
  }

  const [
    { createAiosProgram },
    { createAiosDispatch },
    { getRuntimeVersion },
  ] = await Promise.all([
    import('./lib/tooling/cli/commander/commander-app.mjs'),
    import('./lib/tooling/cli/dispatch/dispatch.mjs'),
    import('./lib/tooling/cli/dispatch/runtime.mjs'),
  ]);

  const program = createAiosProgram({
    version: await getRuntimeVersion(rootDir),
    dispatch: createAiosDispatch({ rootDir, projectRoot, stdinText }),
  });
  await program.parseAsync(argv);
}

main().catch(async (error) => {
  const message = error instanceof Error ? error.message : String(error);
  process.stderr.write(`${message}\n`);
  if (error?.refusal === true) {
    // 守卫拒绝自带可操作的一行结论，不再刷堆栈。
  } else if (error?.usage === true || isUsageError(message)) {
    // 用法错误只补一句帮助，绝不漏堆栈——那是给调用方的假“内部故障”。
    const { getRootHelpText } = await import('./lib/tooling/cli/help/help.mjs');
    process.stderr.write(getRootHelpText());
  } else if (error instanceof Error && error.stack) {
    process.stderr.write(`${error.stack}\n`);
  }
  process.exitCode = 1;
});
