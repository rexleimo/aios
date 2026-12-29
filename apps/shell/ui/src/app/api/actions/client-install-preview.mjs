import { createPreviewStore, previewDigest } from '../preview-store.mjs';

/** @typedef {{ issue: (input: { id: string, argv: string[], exitCode: number }) => { id: string, expiresAt: number } | null, consume: (id: string) => { digest: string } | null, revoke: (id: string) => void }} PreviewStore */
/** @typedef {{ context: string[], now?: () => number, ttlMs?: number, previews?: PreviewStore, previewActions?: string[], applyActions?: string[] }} SetupPreviewGateOptions */
/** @typedef {{ issue: (input: { id: string, argv: string[], exitCode: number }) => { id: string, expiresAt: number } | null, authorize: (input: { id: string, client?: string, confirm?: unknown, previewId?: unknown, argv: string[] }) => { ok: true } | { ok: false, error: string }, revoke: (previewId: unknown) => void }} SetupPreviewGate */

function installDigest(argv, context) {
  // `--dry-run` and the non-interactive apply flag select the execution mode. The
  // client, component set, project and CLI path remain part of the bound command.
  return previewDigest(argv.filter((arg) => arg !== '--yes'), context);
}

/**
 * Binds setup writes to a successful, recent dry-run with the same fixed argv.
 * The store is injectable so the route and focused tests share the same protocol.
 * @param {SetupPreviewGateOptions} options
 * @returns {SetupPreviewGate}
 */
export function createSetupPreviewGate({
  context,
  now,
  ttlMs,
  previews = createPreviewStore({ now, ttlMs }),
  previewActions = [],
  applyActions = [],
}) {
  const previewIds = new Set(previewActions);
  const applyIds = new Set(applyActions);
  return {
    issue({ id, argv, exitCode }) {
      if (!previewIds.has(id) || Number(exitCode) !== 0) return null;
      return previews.issue(installDigest(argv, context));
    },
    authorize({ id, confirm, previewId, argv }) {
      if (!applyIds.has(id)) return { ok: true };
      const approval = typeof previewId === 'string' ? previews.consume(previewId) : null;
      if (confirm !== true) return { ok: false, error: 'confirmation-required' };
      if (!approval || approval.digest !== installDigest(argv, context)) {
        return { ok: false, error: 'preview-required' };
      }
      return { ok: true };
    },
    revoke(previewId) {
      if (typeof previewId === 'string') previews.revoke(previewId);
    },
  };
}

export function createClientInstallPreviewGate({ context, now, ttlMs, previews = createPreviewStore({ now, ttlMs }) }) {
  return createSetupPreviewGate({
    context,
    now,
    ttlMs,
    previews,
    previewActions: ['client.setup.preview'],
    applyActions: ['client.setup.apply'],
  });
}

export function createRuntimeInstallPreviewGate({ context, now, ttlMs, previews = createPreviewStore({ now, ttlMs }) }) {
  return createSetupPreviewGate({
    context,
    now,
    ttlMs,
    previews,
    previewActions: ['runtime.setup.preview'],
    applyActions: ['runtime.setup.apply'],
  });
}
