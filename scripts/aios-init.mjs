#!/usr/bin/env node
// scripts/aios-init.mjs — 薄壳入口，逻辑在 scripts/lib/environment/aios-init/
import { existsSync } from 'node:fs';
import { resolve, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

import { initWorkspace } from './lib/memory/contextdb/runtime/workspace.mjs';
import { buildSkillIndex, writeSkillIndex } from './lib/memory/contextdb/registry/skill-index.mjs';
import { ensurePersonaLayer } from './lib/memory/memo/care/persona.mjs';
import { ensureWorkspaceMemorySession } from './lib/memory/memo/care/workspace-memory.mjs';
import { AGENT_CONFIG, detectAgents, ensureMarker } from './lib/environment/aios-init/agent-config.mjs';
import { ensureHook } from './lib/environment/aios-init/hooks.mjs';
import { ensureCompressionTools } from './lib/environment/aios-init/compression-tools.mjs';
import { ensureRexHarness } from './lib/clients/rex-harness/runtime.mjs';
import { reconcileLegacyWorkflowSurface } from './lib/execution/workflows/surface/rex-workflow-surface-lifecycle.mjs';

const AIOS_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..');

async function ensureWorkspace(workspaceRoot, { dryRun = false } = {}) {
  if (dryRun) return { workspace: 'would-init' };
  const ws = await initWorkspace(workspaceRoot);
  const index = await buildSkillIndex(workspaceRoot);
  await writeSkillIndex(workspaceRoot, index);
  try { ensurePersonaLayer('persona', { env: process.env }); }
  catch (e) { console.warn(`[warn] persona init skipped: ${e.message}`); }
  try { ensurePersonaLayer('user', { env: process.env }); }
  catch (e) { console.warn(`[warn] user profile init skipped: ${e.message}`); }
  try { ensureWorkspaceMemorySession(workspaceRoot); }
  catch (e) { console.warn(`[warn] workspace memory init skipped: ${e.message}`); }
  return {
    workspace: ws.created ? 'created' : 'existing',
    skillIndex: `${index.skills.length} skills indexed`,
  };
}

/**
 * 中文注释：AIOS 的规划入口必须先确认 rex-harness 存在；源码 checkout 可在 init 时补齐 submodule，
 * Release 安装则直接使用随包分发的固定内容。
 */
export async function ensureAiosPlanningKernel({
  rootDir = AIOS_ROOT,
  dryRun = false,
  adoptLegacySuperpowers = false,
  io = console,
  ensureRexHarnessImpl = ensureRexHarness,
  reconcileLegacyWorkflowSurfaceImpl = reconcileLegacyWorkflowSurface,
} = {}) {
  let report = await ensureRexHarnessImpl({ rootDir, fix: false, io });
  if (report.ready) {
    io.log(`[ok] rex-harness planning kernel ready${report.version ? ` (v${report.version})` : ''}`);
    const reconciliation = await reconcileLegacyWorkflowSurfaceImpl({
      io,
      dryRun,
      adoptLegacySuperpowers,
    });
    return Object.freeze({ ...report, reconciliation });
  }

  if (dryRun) {
    io.log(`[plan] initialize required rex-harness: ${report.fixHint}`);
    return report;
  }

  report = await ensureRexHarnessImpl({ rootDir, fix: true, io });
  if (!report.ready) {
    throw new Error(`rex-harness is required for AIOS intelligent planning: ${report.fixHint}`);
  }
  io.log(`[ok] rex-harness planning kernel ready${report.version ? ` (v${report.version})` : ''}`);
  const reconciliation = await reconcileLegacyWorkflowSurfaceImpl({
    io,
    dryRun,
    adoptLegacySuperpowers,
  });
  return Object.freeze({ ...report, reconciliation });
}

/**
 * Init determines the installed client set, then lets the bundled Rex API
 * project the same workflow entry into their global discovery roots.
 */
export async function installRexWorkflowSkills({
  agents = [],
  workspaceRoot,
  rootDir = AIOS_ROOT,
  mode = 'entry-only',
  dryRun = false,
  io = console,
  installRexClientProjectionsImpl = null,
} = {}) {
  if (agents.length === 0) {
    return Object.freeze({ status: 'unchanged', clients: [] });
  }
  if (dryRun) {
    io.log(`[plan] would project Rex workflow skills for: ${agents.join(', ')}`);
    return Object.freeze({ status: 'would-install', clients: Object.freeze([...agents]) });
  }

  const installRexClientProjections = installRexClientProjectionsImpl
    ?? (await import('./lib/clients/rex-harness/client-projection.mjs')).installRexClientProjections;
  return installRexClientProjections({
    rootDir,
    projectRoot: workspaceRoot,
    client: agents,
    scope: 'global',
    mode,
    io,
  });
}

function usage() {
console.log(`Usage: aios init [--agent <claude|codex|gemini|opencode|hermes|grok|workbuddy|pi|zcode|qoder>] [--all] [--dry-run] [--adopt-legacy-superpowers] [--yes] [--yes-compression-tools] [--yes-headroom-mcp]

Initialize AIOS ContextDB for this project. Idempotent — safe to run multiple times.

Options:
  --agent <name>              Init only the specified agent
  --all                      Init all agents (even if CLI not detected)
  --dry-run                  Preview what would be done without writing files
  --adopt-legacy-superpowers Explicit cleanup; preview first with --dry-run
  --yes                        Authorize unattended installs (RTK/Caveman/Headroom + MCP)
  --yes-compression-tools    Authorize unattended RTK/Caveman/Headroom installation
  --yes-headroom-mcp         Authorize unattended Gemini/Grok Headroom MCP registration
  --pi-compat-self-heal    Repair undeclared developer-role compat in Pi-global models.json (additive, reasoning relays only)`);
}

export async function main(argv = process.argv.slice(2)) {
  if (argv.includes('-h') || argv.includes('--help')) {
    usage();
    process.exit(0);
  }

  const dryRun = argv.includes('--dry-run');
  const adoptLegacySuperpowers = argv.includes('--adopt-legacy-superpowers');
  const allFlag = argv.includes('--all');
  const yesFlag = argv.includes('--yes');
  const yesCompressionTools = yesFlag || argv.includes('--yes-compression-tools');
  const yesHeadroomMcp = yesFlag || argv.includes('--yes-headroom-mcp');
  const piCompatSelfHeal = argv.includes('--pi-compat-self-heal');
  const agentIdx = argv.indexOf('--agent');
  const requestedAgent = agentIdx !== -1 ? argv[agentIdx + 1] : '';

  if (requestedAgent && !AGENT_CONFIG[requestedAgent]) {
    console.error(`Unknown agent: ${requestedAgent}. Supported: claude, codex, gemini, opencode, hermes, grok, workbuddy, pi, zcode, qoder`);
    process.exit(1);
  }

  const workspaceRoot = resolve(process.cwd());
  await ensureAiosPlanningKernel({
    rootDir: AIOS_ROOT,
    dryRun,
    adoptLegacySuperpowers,
    io: console,
  });
  const agents = requestedAgent
    ? [requestedAgent]
    : allFlag
      ? Object.keys(AGENT_CONFIG)
      : detectAgents();

  if (agents.length === 0) {
    console.log('No supported AI coding agents detected.');
    console.log('Supported: claude, codex, gemini, opencode, hermes, grok, workbuddy, pi, zcode, qoder');
    console.log('Use --all to initialize for all agents regardless of detection.');
    process.exit(0);
  }

  console.log(`AIOS Init${dryRun ? ' (dry-run)' : ''}`);
  console.log(`Workspace: ${workspaceRoot}`);
  console.log(`Agents detected: ${agents.join(', ')}`);
  console.log('');

  // 1. Workspace + memory layers
  const wsResult = await ensureWorkspace(workspaceRoot, { dryRun });
  if (!dryRun) {
    console.log(`Workspace: ${wsResult.workspace} (${wsResult.skillIndex})`);
  }

  // 1b. 社区压缩工具 RTK + Caveman + Headroom 自动检测+安装
  console.log('');
  console.log('== Compression Tools (RTK + Caveman + Headroom) ==');
  const toolResult = await ensureCompressionTools({
    dryRun,
    yesCompressionTools,
    yesHeadroomMcp,
    agents,
  });
  console.log(`  Headroom: ${toolResult.headroom}`);
  for (const [runtimeId, status] of Object.entries(toolResult.headroomMcp)) {
    console.log(`  Headroom MCP (${runtimeId}): ${status}`);
  }
  console.log('');

  // 2. Per-agent config
  const dedupedConfigs = new Set();
  for (const agent of agents) {
    const cfg = AGENT_CONFIG[agent];
    if (!cfg) continue;
    if (dedupedConfigs.has(cfg.configFile)) {
      console.log(`${agent}: shares ${cfg.configFile} (already processed)`);
      continue;
    }
    dedupedConfigs.add(cfg.configFile);

    const markerResult = ensureMarker(workspaceRoot, cfg.configFile, { dryRun });
    const markerIcon = dryRun ? '?' : markerResult.action === 'skip' ? '✓' : '+';
    console.log(`${markerIcon} ${cfg.configFile}: ${markerResult.reason}`);

    if (cfg.hasHook) {
      const hookResult = ensureHook(workspaceRoot, agent, { dryRun, aiosRoot: AIOS_ROOT });
      if (hookResult) {
        const hookIcon = dryRun ? '?' : hookResult.action === 'skip' ? '✓' : '+';
        console.log(`${hookIcon} ${cfg.hookFile}: ${hookResult.reason}`);
      }
    } else if (agent !== 'codex') {
      console.log(`- ${agent}: no hook support (bridge provides save guard)`);
    }
  }

  if (agents.includes('codex') && !dryRun) {
    const { installCodexDelivery } = await import('./lib/environment/aios-init/codex-delivery.mjs');
    const installation = await installCodexDelivery(workspaceRoot, AIOS_ROOT);
    console.log('- codex delivery configuration: ' + installation.status);
  }

  // 2b. MCP config migration — write browser/auth/shell MCP servers to all client home configs
  console.log('');
  console.log('== MCP Config Migration ==');
  try {
    const { migrateBrowserMcpConfig } = await import('./lib/tooling/components/browser/mcp/mcp-migration.mjs');
    const mcpResult = await migrateBrowserMcpConfig({ rootDir: workspaceRoot, io: console, dryRun });
    console.log(`  MCP: created=${mcpResult.created} updated=${mcpResult.updated} unchanged=${mcpResult.unchanged} errors=${mcpResult.errors}`);
  } catch (err) {
    console.warn(`[warn] MCP config migration: ${err.message}`);
  }

  // 3. Global scope skill install — copy skills to each client's home directory
  if (dryRun) {
    console.log('\n== Global Skill Install ==');
    console.log('  (dry-run: would install skills globally)');
  } else {
    console.log('');
    console.log('== Global Skill Install ==');
    try {
      const { installContextDbSkills } = await import('./lib/tooling/components/skills/lifecycle/install.mjs');
      await installContextDbSkills({
        // 中文注释：rootDir 必须是 AIOS 安装根（catalog 与 skill-sources 所在），
        // 不能传客户端工作区——否则 manifest 永远找不到，全局 skill 目录静默失败。
        rootDir: AIOS_ROOT,
        client: 'all',
        scope: 'global',
        installMode: 'copy',
        io: console,
      });
    } catch (err) {
      console.warn(`[warn] global skill install: ${err.message}`);
    }
  }

  // 2c. Pi extension registration — govern Pi's plugin surface on install.
  // Project scope stays manual: .pi resources load only after Pi trust.
  if (agents.includes('pi')) {
    console.log('');
    console.log('== Pi Extension ==');
    try {
      const { getClientHomes } = await import('./lib/foundation/platform/paths.mjs');
      const {
        ensurePiExtensionRegistered,
        resolveBundledPiExtensionPath,
        resolvePiSettingsPath,
      } = await import('./lib/tooling/components/integrations/pi/extension-settings.mjs');
      const result = ensurePiExtensionRegistered({
        settingsPath: resolvePiSettingsPath(getClientHomes(process.env).pi),
        extensionPath: resolveBundledPiExtensionPath(AIOS_ROOT),
        dryRun,
        io: console,
      });
      console.log(`  Pi extension (${result.action}): ${result.settingsPath}`);
    } catch (err) {
      console.warn(`[warn] Pi extension registration: ${err.message}`);
    }
    // 2d. Pi MCP bridge — seed AIOS-managed servers into the Pi-global
    // mcp.json (read by both carriers), then pick the carrier: pi >= 0.99.0
    // ships a built-in MCP extension and needs no adapter; older pi installs
    // the pinned pi-mcp-adapter (resolvePiMcpMode; detection failure stays
    // on the adapter). Network failures stay warnings: offline machines keep
    // the extension + project .mcp.json path.
    try {
      const { getClientHomes } = await import('./lib/foundation/platform/paths.mjs');
      const {
        buildAiosPiMcpServers,
        ensurePiMcpAdapter,
        resolvePiMcpJsonPath,
      } = await import('./lib/tooling/components/integrations/pi/mcp-adapter.mjs');
      const { isBrowserMcpRuntimeInstalled } = await import('./lib/tooling/components/browser/runtime/runtime-readiness.mjs');
      const { execFile } = await import('node:child_process');
      const run = (cmd, args) => new Promise((resolveRun, rejectRun) => {
        // Windows npm shims (pi.cmd/pi.ps1) only resolve through a shell;
        // args are AIOS-controlled constants, never user input.
        // windowsHide: 本脚本可能在无控制台的宿主里跑（GUI 客户端 / 桌面壳），不隐藏就会弹黑窗。
        const options = process.platform === 'win32'
          ? { timeout: 120000, shell: true, windowsHide: true }
          : { timeout: 120000, windowsHide: true };
        execFile(cmd, args, options, (error, stdout, stderr) => {
          if (error) {
            rejectRun(new Error(`pi ${args.join(' ')} failed: ${String(stderr || error.message).trim()}`));
            return;
          }
          resolveRun({ stdout: String(stdout || '') });
        });
      });
      // Headroom MCP for Pi rides the same managed mcp.json merge (the
      // headroom-mcp config-file chain is a structural no-op for Pi in both
      // carrier modes). Gated behind the same consent flag as the
      // gemini/grok/hermes registrations; the binary is resolved read-only —
      // install stays owned by ensureCompressionTools.
      let headroomExecutable = '';
      if (yesHeadroomMcp) {
        const { resolveHeadroomExecutable } = await import('./lib/environment/aios-init/headroom-installer.mjs');
        headroomExecutable = await resolveHeadroomExecutable({});
      }
      const mcp = await ensurePiMcpAdapter({
        mcpJsonPath: resolvePiMcpJsonPath(getClientHomes(process.env).pi),
        servers: buildAiosPiMcpServers({
          aiosRoot: AIOS_ROOT,
          browserRuntime: isBrowserMcpRuntimeInstalled({ rootDir: AIOS_ROOT }),
          headroomExecutable,
        }),
        dryRun,
        io: console,
        run,
      });
      console.log(`  Pi MCP (mode ${mcp.mode}, mcp.json ${mcp.mcpAction}, adapter ${mcp.adapter}): ${mcp.mcpJsonPath}`);
      if (mcp.adapter === 'installed-conflicts') {
        console.log('  [hint] Optional: pi remove npm:pi-mcp-adapter restores built-in MCP (sessions keep working via the adapter meanwhile).');
      }
      if (mcp.keptDiffers.length > 0) {
        console.log(`  Pi MCP kept user-edited servers: ${mcp.keptDiffers.join(', ')}`);
      }
      // 2d(iii). Project .mcp.json advisory — the Pi-global file carries the
      // cwd-less AIOS servers plus the browser server once its runtime is
      // installed; shell/auth still reach Pi through the project-level
      // .mcp.json that the pi-mcp-adapter reads directly.
      if (!dryRun && !existsSync(resolve(workspaceRoot, '.mcp.json'))) {
        console.log('  [hint] No project .mcp.json: Pi sees only the global AIOS servers (code-review-graph, aios-memory, aios-bridge, plus browser/headroom when their runtimes are installed).');
        console.log('  [hint] Shell/auth servers need a project-level .mcp.json (run aios init --agent claude to generate one, then re-run this command).');
      }
    } catch (err) {
      console.warn(`[warn] Pi MCP bridge setup: ${err.message}`);
    }
    // 2e. Pi models.json compat self-heal — additive repair for reasoning relays whose
    // developer-role compat was never declared. Explicit consent only: without
    // --pi-compat-self-heal this audits read-only and advises; the flag authorizes the
    // write to the user's global models.json. Dry runs preview, never write.
    try {
      const { getClientHomes } = await import('./lib/foundation/platform/paths.mjs');
      const { resolvePiModelsJsonPath, runPiCompatStep } = await import('./lib/tooling/components/integrations/pi/compat-self-heal.mjs');
      await runPiCompatStep({
        modelsPath: resolvePiModelsJsonPath(getClientHomes(process.env).pi),
        consent: piCompatSelfHeal,
        dryRun,
        io: console,
      });
    } catch (err) {
      console.warn(`[warn] Pi compat self-heal: ${err.message}`);
    }
  }

  // 2f. ZCode agents plugin — ZCode has no project-scope subagent definitions;
  // rex role cards ship as a local inline ZCode plugin (agents/ directory)
  // registered through the user-level plugins.dirs config, so every ZCode
  // session gets them as executable subagents.
  if (agents.includes('zcode')) {
    console.log('');
    console.log('== ZCode Agents Plugin ==');
    try {
      const { getClientHomes } = await import('./lib/foundation/platform/paths.mjs');
      const { installAiosZcodeAgentsPlugin } = await import('./lib/tooling/components/integrations/zcode/agents-plugin.mjs');
      const result = installAiosZcodeAgentsPlugin({
        aiosRoot: AIOS_ROOT,
        zcodeHome: getClientHomes(process.env).zcode,
        dryRun,
        io: console,
      });
      console.log(`  Agents plugin (${result.status}): ${result.pluginDir} (${result.agentsCount} agents)`);
    } catch (err) {
      console.warn(`[warn] ZCode agents plugin setup: ${err.message}`);
    }
  }

  console.log('');
  console.log('== Rex Workflow Skills ==');
  try {
    await installRexWorkflowSkills({
      agents,
      workspaceRoot,
      rootDir: AIOS_ROOT,
      dryRun,
      io: console,
    });
  } catch (err) {
    console.warn(`[warn] Rex workflow skill projection: ${err.message}`);
  }

  if (dryRun) {
    console.log('\nDry-run complete. Run without --dry-run to apply.');
  } else {
    if (agents.includes('codex')) {
      const { codexDeliveryCheck } = await import('./lib/environment/doctor/codex-delivery.mjs');
      const check = await codexDeliveryCheck({ projectRoot: workspaceRoot, rootDir: AIOS_ROOT, client: 'codex' });
      console.log('[' + check.status + '] Codex delivery ' + check.note);
      console.log(check.fix);
      console.log('Recheck with aios doctor --client codex.');
    }
    console.log(`\nDone. Run your agent directly to start using the context registry.`);
  }
}

// 兼容直接调用：cli/dispatch.mjs 中 init 命令通过 import({ main }) 引用
export { main as default };

if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) {
  main().catch((error) => {
    console.error(error.message || String(error));
    process.exit(1);
  });
}
