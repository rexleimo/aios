export const LIFECYCLE_COMMAND_SPECS = [
  {
    name: 'rex [args...]',
    description: 'Run bundled rex-harness without a global PATH installation',
  },
  {
    name: 'status',
    description: 'Show unified AIOS readiness status',
    options: [
      ['--format <format>', 'Output format'],
      ['--json', 'Output JSON'],
    ],
  },
  {
    name: 'agents',
    description: 'Inspect AIOS default agent catalogue',
    options: [
      ['--strict', 'Fail when candidate agents are not smoke-verified'],
      ['--format <format>', 'Output format'],
      ['--json', 'Output JSON'],
    ],
  },
  {
    name: 'setup',
    description: 'Install AIOS integrations',
    options: [
      ['--components <list>', 'Comma list of components to install'],
      ['--mode <mode>', 'Integration mode: all, repo-only, opt-in, off'],
      ['--client <client>', 'Target client'],
      ['--scope <scope>', 'Skill install scope'],
      ['--project-root <path>', 'Project root for project-scoped skill installs (default: current directory)'],
      ['--install-mode <mode>', 'Skill install mode'],
      ['--skills <list>', 'Comma list of skill names'],
      ['--adopt-legacy-superpowers', 'Explicit cleanup; preview first with the standalone reconciler --dry-run'],
      ['--skip-playwright-install', 'Skip browser-use runtime installation'],
      ['--skip-doctor', 'Skip post-install doctor checks'],
      ['--yes', 'Skip interactive confirmations'],
      ['--retry', 'Resume from components that are not yet installed'],
      ['--force', 'Reinstall all components even if already installed'],
    ],
  },
  {
    name: 'update',
    description: 'Update AIOS and AIOS integrations',
    options: [
      ['--self-update', 'Refresh AIOS before component updates'],
      ['--check', 'Check for a compatible AIOS update without installing'],
      ['--skip-self-update', 'Only update selected integrations'],
      ['--components <list>', 'Comma list of components to update'],
      ['--mode <mode>', 'Integration mode: all, repo-only, opt-in, off'],
      ['--client <client>', 'Target client'],
      ['--scope <scope>', 'Skill install scope'],
      ['--project-root <path>', 'Project root for project-scoped skill installs (default: current directory)'],
      ['--install-mode <mode>', 'Skill install mode'],
      ['--skills <list>', 'Comma list of skill names'],
      ['--adopt-legacy-superpowers', 'Explicit cleanup; preview first with the standalone reconciler --dry-run'],
      ['--with-playwright-install', 'Force browser-use runtime installation'],
      ['--skip-doctor', 'Skip post-update doctor checks'],
      ['--yes', 'Confirm Shell runtime and privacy guard writes'],
    ],
  },
  {
    name: 'uninstall',
    description: 'Remove selected AIOS integrations',
    options: [
      ['--components <list>', 'Comma list of components to remove'],
      ['--client <client>', 'Target client'],
      ['--scope <scope>', 'Skill uninstall scope'],
      ['--project-root <path>', 'Project root for project-scoped skill removals (default: current directory)'],
      ['--skills <list>', 'Comma list of skill names'],
      // 中文注释（2026-10-27 P0）：移除在旧行为里是“默认值就能发生”的动作，现在需要显式意图。
      // 沿用仓库已有的 `--yes` token（setup 先用的），不另造新词。
      ['--yes', 'Confirm destructive removal; without it uninstall only previews'],
    ],
  },
];
