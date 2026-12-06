import { Command } from 'commander';

const SUBCOMMANDS = ['ensure', 'install', 'status', 'doctor', 'update', 'build', 'uninstall'];

function buildCodemapCli() {
  return new Command()
    .name('codemap')
    .helpOption(false)
    .exitOverride()
    .allowUnknownOption(false)
    .allowExcessArguments(false)
    .argument('[subcommand]')
    .option('--client <client>', 'Target client (default: all)')
    .option('--project-root <path>', 'Project root (default: current directory)')
    .option('--dry-run', 'Preview without writing')
    .option('--json', 'JSON output')
    .option('--fix', 'Apply supported repairs (doctor)')
    .option('--background', 'Start install in the background')
    .option('--quiet', 'Suppress routine output');
}

export function parseCodemapArgs(argv = []) {
  const rest = argv.slice(1);
  const help = rest.includes('-h') || rest.includes('--help');
  if (help) {
    return { mode: 'help', help: true, command: 'codemap', options: { subcommand: 'ensure' } };
  }
  const parsed = buildCodemapCli().parse(rest, { from: 'user' });
  const flags = parsed.opts();
  const subcommand = String(parsed.args?.[0] || 'ensure').toLowerCase();
  if (!SUBCOMMANDS.includes(subcommand)) {
    throw new Error(`codemap requires subcommand: ${SUBCOMMANDS.join(', ')}`);
  }
  return {
    mode: 'command',
    help: false,
    command: 'codemap',
    options: {
      subcommand,
      client: flags.client || 'all',
      projectRoot: flags.projectRoot,
      dryRun: flags.dryRun === true,
      json: flags.json === true,
      fix: flags.fix === true,
      background: flags.background === true,
      quiet: flags.quiet === true,
    },
  };
}
