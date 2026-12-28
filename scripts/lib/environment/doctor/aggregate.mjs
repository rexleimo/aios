import path from 'node:path';

import { inspectBootstrapTask } from '../../../doctor-bootstrap-task.mjs';
import { doctorBrowserMcp } from '../../tooling/components/browser/browser.mjs';
import { doctorCodemap } from '../../tooling/components/codemap/codemap.mjs';
import { doctorNativeEnhancements } from '../../tooling/components/native.mjs';
import { doctorPiBridge } from '../../tooling/components/integrations/pi/doctor.mjs';
import { doctorZcodeAgents } from '../../tooling/components/integrations/zcode/doctor.mjs';
import { doctorContextDbShell } from '../../tooling/components/shell.mjs';
import { doctorContextDbSkills } from '../../tooling/components/skills/skills.mjs';
import { getDisabledGateIds, isHarnessGateEnabled } from '../../execution/harness/ops/profile.mjs';
import { commandExists, captureCommand, runCommand } from '../../foundation/platform/process.mjs';
import { doctorRexHarness, isAiosRuntimeRoot } from '../../clients/rex-harness/runtime.mjs';
import { inspectProjectionDelivery } from './aggregate/projection-drift-gate.mjs';
import { inspectTokenDiscipline, printTokenDisciplineReport } from '../../execution/token-discipline/index.mjs';
import { reconcileLegacyWorkflowSurface } from '../../execution/workflows/surface/rex-workflow-surface-lifecycle.mjs';
import { runNativeOnlyDoctor } from './aggregate/native-only.mjs';
import { inspectRuntimeOwner } from './runtime-owner.mjs';
import { addDoctorCheck, countEffectiveWarnLines, logSkippedGate, printCaptured, printDoctorCheckSummary } from './aggregate/reporting.mjs';

export { countEffectiveWarnLines } from './aggregate/reporting.mjs';

export async function runDoctorSuite({
  rootDir,
  projectRoot = rootDir,
  strict = false,
  globalSecurity = false,
  client = 'all',
  nativeOnly = false,
  verbose = false,
  fix = false,
  dryRun = false,
  profile = 'standard',
  tokenProfile = 'balanced',
  io = console,
  env = process.env,
  deps = {},
} = {}) {
  let effectiveWarns = 0;
  const disabledGates = getDisabledGateIds(env);
  const checks = [];

  io.log('AIOS Verify');
  io.log('-----------');
  io.log(`Repo: ${rootDir}`);
  if (projectRoot && projectRoot !== rootDir) {
    io.log(`Project: ${projectRoot}`);
  }
  io.log(`Strict: ${strict}`);
  io.log(`Client: ${client}`);
  io.log(`Profile: ${profile}`);
  io.log(`Verbose: ${verbose}`);
  io.log(`Fix: ${fix}`);
  io.log(`DryRun: ${dryRun}`);

  if (nativeOnly) {
    const runtimeOwner = inspectRuntimeOwner({ rootDir, fix, dryRun, io });
    const nativeResult = await runNativeOnlyDoctor({
      rootDir,
      projectRoot,
      client,
      verbose,
      fix,
      dryRun,
      env,
      io,
    });
    if (!runtimeOwner.ok) {
      io.log('[warn] runtime-owner issues remain; rerun doctor --fix or inspect the listed paths');
      nativeResult.exitCode = 1;
    }
    return nativeResult;
  }

  const runtimeOwner = inspectRuntimeOwner({ rootDir, fix, dryRun, io });
  addDoctorCheck(checks, {
    id: 'doctor:runtime-owner',
    item: 'stable AIOS runtime owner and client entrypoints',
    status: runtimeOwner.ok ? 'ok' : 'error',
    fix: runtimeOwner.ok ? 'Runtime owner is converged.' : 'Run: aios doctor --fix',
    note: `issues=${runtimeOwner.issues.length}; changed=${runtimeOwner.changed.length}`,
  });
  if (!runtimeOwner.ok) effectiveWarns += 1;

  io.log('');
  io.log('== doctor-rex-harness ==');
  if (isAiosRuntimeRoot(rootDir)) {
    // 中文注释：rex-harness 是 AIOS 智能规划的硬依赖，不随 token/profile 门禁关闭。
    const rexDoctor = deps.doctorRexHarness ?? doctorRexHarness;
    const rexResult = await rexDoctor({ rootDir, fix, io });
    effectiveWarns += rexResult.effectiveWarnings + rexResult.errors;
    addDoctorCheck(checks, {
      id: 'doctor:rex-harness',
      item: 'rex-harness intelligent-planning kernel',
      status: rexResult.errors > 0 ? 'error' : 'ok',
      fix: rexResult.fixHint || 'Bundled rex-harness is ready.',
      note: `ready=${rexResult.ready}; version=${rexResult.version || 'unknown'}; attemptedFix=${rexResult.attemptedFix}`,
    });
    if (rexResult.ready) {
      const workflowSurface = await reconcileLegacyWorkflowSurface({
        reconciler: deps.reconcileRexWorkflowSurface,
        dryRun: dryRun || !fix,
        io,
      });
      const workflowStatus = workflowSurface.status === 'inspection-failed'
        ? 'error'
        : workflowSurface.conflicts.length > 0 ? 'warn' : 'ok';
      if (workflowStatus !== 'ok') effectiveWarns += 1;
      addDoctorCheck(checks, {
        id: 'doctor:rex-workflow-surface',
        item: 'AIOS-managed legacy Superpowers workflow projection',
        status: workflowStatus,
        fix: workflowStatus === 'ok'
          ? 'Rex workflow surface is converged.'
          : 'Run doctor --fix after resolving the reported ownership conflict.',
        note: `status=${workflowSurface.status}; removed=${workflowSurface.removed.length}; conflicts=${workflowSurface.conflicts.length}`,
      });
    }
  } else {
    addDoctorCheck(checks, {
      id: 'doctor:rex-harness',
      item: 'rex-harness intelligent-planning kernel',
      status: 'skip',
      fix: 'Run doctor from an AIOS runtime root to validate the bundled planning kernel.',
      note: 'root is not an AIOS runtime checkout or release install',
    });
  }

  io.log('');
  io.log('== doctor-token-discipline ==');
  if (isHarnessGateEnabled('doctor:token-discipline', { profile, disabledGates, profiles: ['minimal', 'standard', 'strict'] })) {
    const tokenInspector = deps.inspectTokenDiscipline ?? inspectTokenDiscipline;
    const tokenReporter = deps.printTokenDisciplineReport ?? printTokenDisciplineReport;
    const tokenResult = tokenInspector({ rootDir, projectRoot: projectRoot || rootDir, profile: tokenProfile });
    tokenReporter(tokenResult, io);
    effectiveWarns += tokenResult.effectiveWarnings;
    addDoctorCheck(checks, {
      id: 'doctor:token-discipline',
      item: 'Token profile discipline and MCP budget hygiene',
      status: tokenResult.effectiveWarnings > 0 ? 'warn' : 'ok',
      fix: `Use --token-profile minimal or disable low-value MCP servers.`,
      note: `enabledMcpServers=${tokenResult.enabledMcpServers}; maxEnabledServers=${tokenResult.maxEnabledServers}; effectiveWarnings=${tokenResult.effectiveWarnings}`,
    });
  } else {
    logSkippedGate(io, 'doctor:token-discipline', profile);
    addDoctorCheck(checks, {
      id: 'doctor:token-discipline',
      item: 'Token profile discipline and MCP budget hygiene',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-contextdb-shell ==');
  if (isHarnessGateEnabled('doctor:shell', { profile, disabledGates, profiles: ['minimal', 'standard', 'strict'] })) {
    const shellDoctor = deps.doctorContextDbShell ?? doctorContextDbShell;
    const shellResult = await shellDoctor({ io });
    effectiveWarns += shellResult.effectiveWarnings;
    addDoctorCheck(checks, {
      id: 'doctor:shell',
      item: 'ContextDB shell wrappers and runtime',
      status: shellResult.effectiveWarnings > 0 ? 'warn' : 'ok',
      fix: 'Preview with: aios setup --components shell --dry-run; apply with --yes after review',
      note: `effectiveWarnings=${shellResult.effectiveWarnings}`,
    });
  } else {
    logSkippedGate(io, 'doctor:shell', profile);
    addDoctorCheck(checks, {
      id: 'doctor:shell',
      item: 'ContextDB shell wrappers and runtime',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-contextdb-skills ==');
  if (isHarnessGateEnabled('doctor:skills', { profile, disabledGates, profiles: ['minimal', 'standard', 'strict'] })) {
    const skillsDoctor = deps.doctorContextDbSkills ?? doctorContextDbSkills;
    const skillsResult = await skillsDoctor({ rootDir, projectRoot, client, io });
    effectiveWarns += skillsResult.effectiveWarnings;
    addDoctorCheck(checks, {
      id: 'doctor:skills',
      item: 'Skill install integrity and repo skill roots',
      status: skillsResult.effectiveWarnings > 0 ? 'warn' : 'ok',
      fix: `Run: aios setup --components skills --client ${client}`,
      note: `effectiveWarnings=${skillsResult.effectiveWarnings}`,
    });
  } else {
    logSkippedGate(io, 'doctor:skills', profile);
    addDoctorCheck(checks, {
      id: 'doctor:skills',
      item: 'Skill install integrity and repo skill roots',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-native ==');
  if (isHarnessGateEnabled('doctor:native', { profile, disabledGates, profiles: ['minimal', 'standard', 'strict'] })) {
    const nativeDoctor = deps.doctorNativeEnhancements ?? doctorNativeEnhancements;
    const nativeResult = await nativeDoctor({ rootDir, projectRoot, client, verbose, fix, dryRun, env, io });
    effectiveWarns += nativeResult.effectiveWarnings + nativeResult.errors;
    addDoctorCheck(checks, {
      id: 'doctor:native',
      item: 'Repo-local native enhancement surfaces',
      status: nativeResult.errors > 0 ? 'error' : (nativeResult.effectiveWarnings > 0 ? 'warn' : 'ok'),
      fix: `Run: aios update --components native --client ${client}`,
      note: `errors=${nativeResult.errors}; effectiveWarnings=${nativeResult.effectiveWarnings}`,
    });
  } else {
    logSkippedGate(io, 'doctor:native', profile);
    addDoctorCheck(checks, {
      id: 'doctor:native',
      item: 'Repo-local native enhancement surfaces',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-pi-bridge ==');
  if (isHarnessGateEnabled('doctor:pi-bridge', { profile, disabledGates, profiles: ['standard', 'strict'] })) {
    const piBridgeDoctor = deps.doctorPiBridge ?? doctorPiBridge;
    const piBridgeResult = await piBridgeDoctor({ aiosRoot: rootDir, env, io });
    if (!piBridgeResult.skipped) {
      effectiveWarns += piBridgeResult.effectiveWarnings + piBridgeResult.errors;
      addDoctorCheck(checks, {
        id: 'doctor:pi-bridge',
        item: 'Pi coding agent MCP bridge (managed servers + adapter)',
        status: piBridgeResult.errors > 0 ? 'error' : (piBridgeResult.effectiveWarnings > 0 ? 'warn' : 'ok'),
        fix: 'Run: aios init --agent pi',
        note: `errors=${piBridgeResult.errors}; effectiveWarnings=${piBridgeResult.effectiveWarnings}; adapter=${piBridgeResult.adapter}`,
      });
    } else {
      addDoctorCheck(checks, {
        id: 'doctor:pi-bridge',
        item: 'Pi coding agent MCP bridge (managed servers + adapter)',
        status: 'skip',
        fix: 'Install the Pi coding agent or run: aios init --agent pi',
        note: 'pi not detected on this machine',
      });
    }
  } else {
    logSkippedGate(io, 'doctor:pi-bridge', profile);
    addDoctorCheck(checks, {
      id: 'doctor:pi-bridge',
      item: 'Pi coding agent MCP bridge (managed servers + adapter)',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-zcode-agents ==');
  if (isHarnessGateEnabled('doctor:zcode-agents', { profile, disabledGates, profiles: ['standard', 'strict'] })) {
    const zcodeAgentsDoctor = deps.doctorZcodeAgents ?? doctorZcodeAgents;
    const zcodeAgentsResult = await zcodeAgentsDoctor({ aiosRoot: rootDir, env, io });
    if (!zcodeAgentsResult.skipped) {
      effectiveWarns += zcodeAgentsResult.effectiveWarnings + zcodeAgentsResult.errors;
      addDoctorCheck(checks, {
        id: 'doctor:zcode-agents',
        item: 'ZCode agents plugin (rex role cards as executable subagents)',
        status: zcodeAgentsResult.errors > 0 ? 'error' : (zcodeAgentsResult.effectiveWarnings > 0 ? 'warn' : 'ok'),
        fix: 'Run: aios init --agent zcode',
        note: `errors=${zcodeAgentsResult.errors}; effectiveWarnings=${zcodeAgentsResult.effectiveWarnings}; agents=${zcodeAgentsResult.agentsInstalled}/${zcodeAgentsResult.agentsExpected}; registered=${zcodeAgentsResult.registered}`,
      });
    } else {
      addDoctorCheck(checks, {
        id: 'doctor:zcode-agents',
        item: 'ZCode agents plugin (rex role cards as executable subagents)',
        status: 'skip',
        fix: 'Install ZCode or run: aios init --agent zcode',
        note: 'ZCode not detected on this machine',
      });
    }
  } else {
    logSkippedGate(io, 'doctor:zcode-agents', profile);
    addDoctorCheck(checks, {
      id: 'doctor:zcode-agents',
      item: 'ZCode agents plugin (rex role cards as executable subagents)',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-security-config ==');
  if (isHarnessGateEnabled('doctor:security', { profile, disabledGates, profiles: ['standard', 'strict'] })) {
    const securityScript = path.join(rootDir, 'scripts', 'doctor-security-config.mjs');
    const securityArgs = [securityScript, '--workspace', rootDir];
    if (globalSecurity) securityArgs.push('--global');
    const securityResult = captureCommand(process.execPath, securityArgs, { cwd: rootDir });
    printCaptured(io, securityResult.stdout);
    printCaptured(io, securityResult.stderr);
    const securityWarns = countEffectiveWarnLines(`${securityResult.stdout}\n${securityResult.stderr}`);
    effectiveWarns += securityWarns;
    addDoctorCheck(checks, {
      id: 'doctor:security',
      item: 'Security config and policy scan',
      status: securityResult.status !== 0 ? 'error' : (securityWarns > 0 ? 'warn' : 'ok'),
      fix: 'Run: node scripts/doctor-security-config.mjs --workspace <repo> --strict',
      note: `exit=${securityResult.status}; effectiveWarnings=${securityWarns}`,
    });
  } else {
    logSkippedGate(io, 'doctor:security', profile);
    addDoctorCheck(checks, {
      id: 'doctor:security',
      item: 'Security config and policy scan',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-bootstrap-task ==');
  if (isHarnessGateEnabled('doctor:bootstrap', { profile, disabledGates, profiles: ['minimal', 'standard', 'strict'] })) {
    const bootstrap = await inspectBootstrapTask(projectRoot || rootDir);
    io.log('Bootstrap Task Doctor');
    io.log('---------------------');
    io.log(`Workspace: ${bootstrap.workspaceRoot}`);
    io.log(`[${bootstrap.status}] ${bootstrap.message}`);
    if (bootstrap.status !== 'ok') {
      effectiveWarns += 1;
    }
    addDoctorCheck(checks, {
      id: 'doctor:bootstrap',
      item: 'Bootstrap task pointer and pending queue',
      status: bootstrap.status === 'ok' ? 'ok' : 'warn',
      fix: 'Run aios once to bootstrap task files, then verify .aios/tasks/.current-task.',
      note: bootstrap.message,
    });
  } else {
    logSkippedGate(io, 'doctor:bootstrap', profile);
    addDoctorCheck(checks, {
      id: 'doctor:bootstrap',
      item: 'Bootstrap task pointer and pending queue',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-browser-mcp ==');
  if (isHarnessGateEnabled('doctor:browser', { profile, disabledGates, profiles: ['standard', 'strict'] })) {
    const browserResult = await doctorBrowserMcp({ rootDir, fix, dryRun, io });
    addDoctorCheck(checks, {
      id: 'doctor:browser',
      item: 'Browser MCP prerequisites and profile health',
      status: browserResult.errors > 0 ? 'error' : (browserResult.effectiveWarnings > 0 ? 'warn' : 'ok'),
      fix: 'Run: aios internal browser doctor --fix (or setup --components browser)',
      note: `errors=${browserResult.errors}; effectiveWarnings=${browserResult.effectiveWarnings}; autoFixHealed=${browserResult.autoFixHealed ?? 0}`,
    });
    if (browserResult.errors > 0) {
      effectiveWarns += 1;
    } else {
      effectiveWarns += browserResult.effectiveWarnings;
    }
  } else {
    logSkippedGate(io, 'doctor:browser', profile);
    addDoctorCheck(checks, {
      id: 'doctor:browser',
      item: 'Browser MCP prerequisites and profile health',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== doctor-codemap ==');
  if (isHarnessGateEnabled('doctor:codemap', { profile, disabledGates, profiles: ['standard', 'strict'] })) {
    const codemapResult = await doctorCodemap({ rootDir, projectRoot: projectRoot || rootDir, client, fix, dryRun, io });
    addDoctorCheck(checks, {
      id: 'doctor:codemap',
      item: 'Code review graph (CRG) installation and graph health',
      status: codemapResult.errors > 0 ? 'error' : (codemapResult.effectiveWarnings > 0 ? 'warn' : 'ok'),
      fix: 'Run: aios internal codemap doctor --fix',
      note: `errors=${codemapResult.errors}; effectiveWarnings=${codemapResult.effectiveWarnings}`,
    });
    if (codemapResult.errors > 0) {
      effectiveWarns += 1;
    } else {
      effectiveWarns += codemapResult.effectiveWarnings;
    }
  } else {
    logSkippedGate(io, 'doctor:codemap', profile);
    addDoctorCheck(checks, {
      id: 'doctor:codemap',
      item: 'Code review graph (CRG) installation and graph health',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== mcp-server build ==');
  if (isHarnessGateEnabled('doctor:mcp-build', { profile, disabledGates, profiles: ['standard', 'strict'] })) {
    const mcpDir = path.join(rootDir, 'mcp-server');
    if (!commandExists('npm')) {
      io.log('[warn] npm not found; skipping mcp-server build');
      effectiveWarns += 1;
      addDoctorCheck(checks, {
        id: 'doctor:mcp-build',
        item: 'mcp-server typecheck/build',
        status: 'warn',
        fix: 'Install Node.js/npm and rerun doctor.',
        note: 'npm not found in PATH',
      });
    } else {
      io.log('+ npm run typecheck');
      runCommand('npm', ['run', 'typecheck'], { cwd: mcpDir });
      io.log('+ npm run build');
      runCommand('npm', ['run', 'build'], { cwd: mcpDir });
      addDoctorCheck(checks, {
        id: 'doctor:mcp-build',
        item: 'mcp-server typecheck/build',
        status: 'ok',
        fix: 'If this check fails, run: cd mcp-server && npm ci && npm run typecheck && npm run build',
      });
    }
  } else {
    logSkippedGate(io, 'doctor:mcp-build', profile);
    addDoctorCheck(checks, {
      id: 'doctor:mcp-build',
      item: 'mcp-server typecheck/build',
      status: 'skip',
      fix: 'Enable gate or run doctor with --profile standard/strict.',
      note: `disabled for profile=${profile}`,
    });
  }

  io.log('');
  io.log('== rex projection delivery ==');
  // 中文注释：工单 C4。送达漂移以前只有一个得人去跑的 CLI，而本仓库 6 份没人管的老副本正是
  // “没人想到要跑”才活下来的；doctor 是所有客户端都会跑的那一趟，所以量度得住在这里。
  // attachmentDrift 不参与定级（工单 C8）：它不是送达失败，把它算进红灯只会让人关掉整条门。
  if (isHarnessGateEnabled('doctor:projection-drift', { profile, disabledGates })) {
    const targetRoot = projectRoot || rootDir;
    const drift = inspectProjectionDelivery({ installRoot: rootDir, projectRoot: targetRoot });
    io.log(drift.line);
    if (drift.drifted) {
      effectiveWarns += 1;
    }
    addDoctorCheck(checks, {
      id: 'doctor:projection-drift',
      item: 'client rex skill projections match the installed skill sources',
      status: drift.drifted ? 'warn' : 'ok',
      fix: drift.fix,
      note: drift.counts,
    });
  } else {
    logSkippedGate(io, 'doctor:projection-drift', profile);
    addDoctorCheck(checks, {
      id: 'doctor:projection-drift',
      item: 'client rex skill projections match the installed skill sources',
      status: 'skip',
      fix: 'Enable the gate to measure projection delivery.',
      note: `disabled for profile=${profile}`,
    });
  }

  if (!disabledGates.has('doctor:codex-delivery')) {
    const { codexDeliveryCheck } = await import('./codex-delivery.mjs');
    const check = await codexDeliveryCheck({ projectRoot, rootDir, env, client });
    if (check) {
      addDoctorCheck(checks, check);
      if (check.status === 'warn') effectiveWarns += 1;
    }
  }
  printDoctorCheckSummary(io, checks);
  io.log('');
  io.log(`[summary] effective_warn=${effectiveWarns}`);
  if (strict && effectiveWarns > 0) {
    io.log('[fail] strict mode: warnings found');
    return { effectiveWarns, exitCode: 1 };
  }

  io.log('[ok] verify-aios complete');
  return { effectiveWarns, exitCode: 0 };
}
