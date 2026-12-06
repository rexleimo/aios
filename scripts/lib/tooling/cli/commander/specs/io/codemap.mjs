export const CODEMAP_COMMAND_SPECS = [
  {
    name: 'codemap',
    description: 'Ensure the code-review-graph map and MCP registration are ready',
    options: [
      ['--client <client>', 'Target client (default: all)'],
      ['--project-root <path>', 'Project root (default: current directory)'],
      ['--dry-run', 'Preview without writing'],
      ['--json', 'JSON output'],
      ['--fix', 'Apply supported repairs (doctor)'],
      ['--background', 'Start install in the background'],
      ['--quiet', 'Suppress routine output'],
    ],
  },
];
