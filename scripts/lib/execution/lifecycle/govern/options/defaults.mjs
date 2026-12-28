export function createDefaultSetupOptions() {
  return {
    components: ['browser', 'shell', 'skills', 'native'],
    wrapMode: 'opt-in',
    client: 'all',
    scope: 'global',
    installMode: 'copy',
    skills: [],
    tokenProfile: 'balanced',
    rexProjectionMode: 'full',
    adoptLegacySuperpowers: false,
    applyClientCostSettings: false,
    skipPlaywrightInstall: false,
    skipDoctor: false,
    dryRun: false,
    yes: false,
    retry: false,
    force: false,
  };
}

export function createDefaultUpdateOptions() {
  return {
    selfUpdate: false,
    check: false,
    components: ['browser', 'shell', 'skills', 'native'],
    wrapMode: 'opt-in',
    client: 'all',
    scope: 'global',
    installMode: 'copy',
    skills: [],
    tokenProfile: 'balanced',
    rexProjectionMode: 'auto',
    adoptLegacySuperpowers: false,
    applyClientCostSettings: false,
    withPlaywrightInstall: false,
    skipDoctor: false,
    dryRun: false,
    yes: false,
  };
}

export function createDefaultUninstallOptions() {
  return {
    components: ['shell', 'skills'],
    client: 'all',
    scope: 'global',
    skills: [],
    // 中文注释（2026-10-27 P0）：默认值必须是“不动手”。旧版本没有这个位，所以
    // 任何走到 runUninstall 的调用都会直接删；现在删除需要调用方显式声明 `--yes`。
    yes: false,
  };
}

export function createDefaultDoctorOptions() {
  return {
    strict: false,
    globalSecurity: false,
    client: 'all',
    profile: 'standard',
    nativeOnly: false,
    verbose: false,
    fix: false,
    dryRun: false,
  };
}

export function createDefaultQualityGateOptions() {
  return {
    mode: 'full',
    profile: 'standard',
    globalSecurity: false,
    sessionId: '',
  };
}

export function createDefaultOrchestrateOptions() {
  return {
    blueprint: '',
    taskTitle: '',
    contextSummary: '',
    planPath: '',
    sessionId: '',
    limit: 10,
    recommendationId: '',
    // 空字符串表示用户没有传参，保留 orchestrate 内部智能默认值。
    dispatchMode: '',
    executionMode: '',
    preflightMode: '',
    format: 'text',
  };
}

export function createDefaultLearnEvalOptions() {
  return {
    sessionId: '',
    limit: 10,
    format: 'text',
    applyDraftId: '',
    applyDrafts: false,
    applyDryRun: false,
  };
}

export function createDefaultEntropyGcOptions() {
  return {
    sessionId: '',
    mode: 'auto',
    retain: 5,
    minAgeHours: 24,
    format: 'text',
  };
}

export function createDefaultSnapshotRollbackOptions() {
  return {
    manifestPath: '',
    sessionId: '',
    jobId: '',
    dryRun: false,
    format: 'text',
  };
}

export function createDefaultReleaseStatusOptions() {
  return {
    statePath: '',
    recent: 10,
    format: 'text',
    strict: false,
    minSamples: 8,
    maxFailureRate: 0.2,
    maxFallbackRate: 0.1,
    wowFailureRateDeltaWarn: 0.05,
    wowFallbackRateDeltaWarn: 0.03,
    outputPath: '',
    historyOutputPath: '',
    historyFormat: 'csv',
    historyDays: 14,
  };
}

export function createDefaultHarnessRunOptions() {
  return {
    subcommand: 'run',
    objective: '',
    sessionId: '',
    workspaceRoot: '',
    provider: 'codex',
    // provider 边界形态：one-shot 每轮冷启动；rpc 复用长会话（仅 --provider pi）。
    transport: 'one-shot',
    profile: 'standard',
    worktree: false,
    baseRef: 'HEAD',
    maxIterations: 20,
    lifecycleHooks: true,
    dryRun: false,
    json: false,
    // 无人值守档位（默认关闭：attended 行为不变，显式 resume 仍是默认重入方式）
    unattended: false,
    quota: null,
    cadenceBaseMs: null,
    cadenceMaxMs: null,
    quietThreshold: null,
    safeBypass: true,
    // 单轮 provider 超时（毫秒，null 用内置默认 30 分钟）；长验证任务可显式放宽。
    turnTimeoutMs: null,
  };
}

export function createDefaultHarnessStatusOptions() {
  return {
    subcommand: 'status',
    sessionId: '',
    workspaceRoot: '',
    json: false,
  };
}

export function createDefaultHarnessResumeOptions() {
  return {
    subcommand: 'resume',
    sessionId: '',
    workspaceRoot: '',
    maxIterations: 20,
    // 中文注释：resume 也需要 dry-run 声明位。harness 子命令开了 allowUnknownOption(true)，
    // 一个没被映射的开关不会报错，只会**悄悄失效** —— 而 --dry-run 的含义是“不要花钱调模型”。
    dryRun: false,
    // provider 边界形态：one-shot 每轮冷启动；rpc 复用长会话（仅 pi provider）。
    transport: 'one-shot',
    lifecycleHooks: true,
    json: false,
    unattended: false,
    quota: null,
    cadenceBaseMs: null,
    cadenceMaxMs: null,
    quietThreshold: null,
    safeBypass: true,
    // 单轮 provider 超时（毫秒，null 用内置默认 30 分钟）；长验证任务可显式放宽。
    turnTimeoutMs: null,
  };
}

export function createDefaultHarnessDashboardOptions() {
  return {
    subcommand: 'dashboard',
    workspaceRoot: '',
    json: false,
  };
}

export function createDefaultHarnessStopOptions() {
  return {
    subcommand: 'stop',
    sessionId: '',
    workspaceRoot: '',
    json: false,
    reason: 'operator-request',
  };
}

export function createDefaultHarnessPauseOptions() {
  return {
    subcommand: 'pause',
    sessionId: '',
    workspaceRoot: '',
    json: false,
    reason: 'operator-pause',
  };
}
