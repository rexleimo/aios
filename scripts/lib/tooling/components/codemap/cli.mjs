import path from 'node:path';

import { buildCodemap, statusCodemap, updateCodemap } from './graph/commands.mjs';
import { doctorCodemap } from './lifecycle/doctor.mjs';
import {
  ensureCodemapInstalled,
  ensureCodemapInstalledInBackground,
  isCodemapReady,
} from './lifecycle/ensure.mjs';
import { installCodemap } from './lifecycle/install.mjs';
import { uninstallCodemap } from './lifecycle/uninstall.mjs';

const SUBCOMMANDS = ['ensure', 'install', 'status', 'doctor', 'update', 'build', 'uninstall'];

function createIo(stdout, quiet) {
  const write = (line = '') => {
    if (!quiet) stdout.write(`${line}\n`);
  };
  return { log: write, warn: write };
}

export async function runCodemapCommand(options = {}, { rootDir, projectRoot = process.cwd(), stdout = process.stdout } = {}) {
  const subcommand = String(options.subcommand || 'ensure').toLowerCase();
  if (!SUBCOMMANDS.includes(subcommand)) {
    throw new Error(`codemap requires subcommand: ${SUBCOMMANDS.join(', ')}`);
  }

  const targetProject = path.resolve(options.projectRoot || projectRoot);
  const client = options.client || 'all';
  const quiet = options.quiet === true;
  const io = createIo(stdout, quiet);
  const context = { rootDir, projectRoot: targetProject, io, client };

  if (subcommand === 'ensure') {
    if (isCodemapReady(targetProject)) {
      if (options.json) stdout.write(`${JSON.stringify({ status: 'ready', projectRoot: targetProject })}\n`);
      else io.log(`[codemap] ready: ${targetProject}`);
      return { status: 'ready', projectRoot: targetProject };
    }
    if (options.background) {
      const result = ensureCodemapInstalledInBackground({
        projectRoot: targetProject,
        rootDir,
        io,
        client,
      });
      if (options.json) stdout.write(`${JSON.stringify(result)}\n`);
      else if (result.status === 'installing' && !quiet) {
        stdout.write(`[codemap] installing in background: ${result.logPath}\n`);
      } else if (result.status === 'failed' && !quiet) {
        stdout.write(`[codemap] background install failed: ${result.reason}\n`);
      }
      return result.status === 'failed' ? { ...result, exitCode: 1 } : result;
    }
    const result = await ensureCodemapInstalled({ projectRoot: targetProject, rootDir, client, io });
    if (result.status === 'failed') {
      if (options.json) stdout.write(`${JSON.stringify(result)}\n`);
      else stdout.write(`[codemap] install failed: ${result.reason}\n`);
      return { ...result, exitCode: 1 };
    }
    if (options.json) stdout.write(`${JSON.stringify(result)}\n`);
    else io.log(`[codemap] ${result.status}: ${targetProject}`);
    return result;
  }

  if (subcommand === 'status') {
    if (!isCodemapReady(targetProject)) {
      if (options.json) {
        stdout.write(`${JSON.stringify({ status: 'missing', projectRoot: targetProject })}\n`);
      } else {
        io.log(`[codemap] not installed: ${targetProject}`);
        io.log('[codemap] run: aios codemap');
      }
      return { status: 'missing', projectRoot: targetProject };
    }
    if (options.json) {
      stdout.write(`${JSON.stringify({ status: 'ready', projectRoot: targetProject })}\n`);
      return { status: 'ready', projectRoot: targetProject };
    }
    await statusCodemap({ projectRoot: targetProject, io });
    return { status: 'ready', projectRoot: targetProject };
  }

  if (subcommand === 'install') {
    return installCodemap({
      rootDir,
      projectRoot: targetProject,
      client,
      dryRun: Boolean(options.dryRun),
      io,
    });
  }

  if (subcommand === 'doctor') {
    return doctorCodemap({
      rootDir,
      projectRoot: targetProject,
      client,
      fix: Boolean(options.fix),
      dryRun: Boolean(options.dryRun),
      io,
    });
  }

  if (subcommand === 'update') {
    return updateCodemap({ projectRoot: targetProject, io });
  }

  if (subcommand === 'build') {
    return buildCodemap({ projectRoot: targetProject, io });
  }

  return uninstallCodemap({
    rootDir,
    projectRoot: targetProject,
    client,
    dryRun: Boolean(options.dryRun),
    io,
  });
}
