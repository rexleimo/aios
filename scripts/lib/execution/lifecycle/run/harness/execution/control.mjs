import {
  readSoloRunStatus,
  readSoloRunSummary,
  requestSoloHarnessPause,
  requestSoloHarnessStop,
  writeSoloRunSummary,
} from '../../../../harness/solo/solo-journal.mjs';
import { renderStatus } from '../session/status.mjs';
import { normalizeText } from '../support/shared.mjs';

const CONTROL_MODES = {
  pause: {
    defaultReason: 'operator-pause',
    request: requestSoloHarnessPause,
    summaryFlags: { stopRequested: false, pauseRequested: true },
  },
  stop: {
    defaultReason: 'operator-request',
    request: requestSoloHarnessStop,
    summaryFlags: { stopRequested: true, pauseRequested: false },
  },
};

export async function handleHarnessControlSubcommand({
  subcommand,
  rootDir,
  options,
  io,
} = {}) {
  const mode = CONTROL_MODES[subcommand];
  if (!mode) return null;

  const existing = await readSoloRunSummary({ rootDir, sessionId: options.sessionId });
  if (!existing) {
    return { exitCode: 1 };
  }
  await mode.request({
    rootDir,
    sessionId: options.sessionId,
    reason: normalizeText(options.reason, mode.defaultReason),
  });
  const summary = await writeSoloRunSummary({
    rootDir,
    ...existing,
    ...mode.summaryFlags,
    updatedAt: new Date().toISOString(),
  });
  const status = await readSoloRunStatus({ rootDir, sessionId: summary.sessionId });
  await renderStatus(io, status, options.json === true);
  return { exitCode: 0, status };
}
