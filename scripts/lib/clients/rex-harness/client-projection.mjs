import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

import { PROJECTION_MARKER } from './projection-drift.mjs';
import { resolveClientSelection } from '../../foundation/clients/registry.mjs';
import { resolveTargetRoot } from '../../tooling/components/skills/catalog.mjs';
import { normalizeScope, resolveHomeMap } from '../../tooling/components/skills/normalizers.mjs';

export const REX_PROJECTION_MODES = Object.freeze(['full', 'entry-only', 'auto']);

/**
 * Inspect whether a target skill root was previously pruned to entry-only mode.
 */
export function detectRexProjectionMode({ targetRoot, entrySkill = 'rex-workflow' } = {}) {
  if (!targetRoot) return 'full';
  const markerPath = path.join(targetRoot, entrySkill, PROJECTION_MARKER);
  if (!fs.existsSync(markerPath)) return 'full';
  try {
    const raw = fs.readFileSync(markerPath, 'utf8');
    const parsed = JSON.parse(raw);
    if (parsed?.projectionMode === 'entry-only') return 'entry-only';
  } catch {
    // Parse/read failure conservatively falls back to full.
  }
  return 'full';
}

/**
 * Remove secondary Rex-projected skill directories while keeping user-owned dirs untouched.
 */
export function pruneRexProjectionToEntryOnly({ targetRoot, entrySkill = 'rex-workflow' } = {}) {
  const kept = [];
  const pruned = [];

  if (!targetRoot || !fs.existsSync(targetRoot)) {
    return { kept, pruned };
  }

  const dirents = fs.readdirSync(targetRoot, { withFileTypes: true });
  for (const entry of dirents) {
    if (!entry.isDirectory()) continue;

    const entryPath = path.join(targetRoot, entry.name);
    const markerPath = path.join(entryPath, PROJECTION_MARKER);
    if (!fs.existsSync(markerPath)) {
      continue;
    }

    if (entry.name === entrySkill) {
      let parsed = {};
      try {
        const raw = fs.readFileSync(markerPath, 'utf8');
        const loaded = JSON.parse(raw);
        if (loaded && typeof loaded === 'object') parsed = loaded;
      } catch {
        parsed = {};
      }
      parsed.projectionMode = 'entry-only';
      fs.writeFileSync(markerPath, `${JSON.stringify(parsed, null, 2)}\n`, 'utf8');
      kept.push(entry.name);
    } else {
      fs.rmSync(entryPath, { recursive: true, force: true });
      pruned.push(entry.name);
    }
  }

  return { kept, pruned };
}

function unique(values) {
  return [...new Set(values)];
}

function requestedClients(client) {
  if (Array.isArray(client)) {
    return unique(client.flatMap((entry) => resolveClientSelection(entry)));
  }
  return resolveClientSelection(client);
}

async function loadRexClientInstaller(rootDir) {
  const modulePath = path.join(path.resolve(rootDir), 'rex-harness', 'src', 'index.mjs');
  try {
    return await import(pathToFileURL(modulePath).href);
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    throw new Error(`unable to load the bundled rex-harness client installer: ${message}`);
  }
}

/**
 * Resolve through the AIOS client registry so every lifecycle entry uses the
 * same six native client identifiers as the rest of the installer.
 */
export function resolveRexProjectionClients(client = 'all') {
  return Object.freeze(requestedClients(client));
}

/**
 * Rex owns the actual copy/conflict behavior. AIOS only selects clients and
 * maps its requested scope to the client discovery roots after the Rex kernel
 * has been prepared.
 */
export async function installRexClientProjections({
  rootDir,
  projectRoot = rootDir,
  client = 'all',
  scope = 'project',
  mode = 'full',
  homeMap = {},
  env = process.env,
  io = console,
} = {}) {
  if (!REX_PROJECTION_MODES.includes(mode)) {
    throw new Error(`unknown rex projection mode "${mode}" (expected one of ${REX_PROJECTION_MODES.join(', ')})`);
  }
  let selectedClients = resolveRexProjectionClients(client);
  const normalizedScope = normalizeScope(scope);
  const homes = resolveHomeMap(homeMap, env);
  const rex = await loadRexClientInstaller(rootDir);
  if (typeof rex.installClientProjection !== 'function' || typeof rex.supportedClients !== 'function') {
    throw new Error('bundled rex-harness does not expose the required client projection API');
  }

  const supported = new Set(rex.supportedClients());
  const unsupported = selectedClients.filter((clientId) => !supported.has(clientId));
  if (unsupported.length > 0) {
    // rex-harness may lag behind AIOS's client registry (e.g. a freshly added
    // client it has not learned to project yet). Skip those gracefully instead
    // of aborting the whole install; only hard-fail when it supports nothing.
    if (supported.size === 0) {
      throw new Error(`bundled rex-harness does not support any AIOS client projection(s): ${unsupported.join(', ')}`);
    }
    io.log(`[warn] skipping unsupported client projection(s): ${unsupported.join(', ')}`);
    selectedClients = selectedClients.filter((clientId) => supported.has(clientId));
  }

  const pruned = [];
  const results = selectedClients.map((clientId) => {
    const targetRoot = resolveTargetRoot({
      rootDir,
      projectRoot,
      clientName: clientId,
      scope: normalizedScope,
      homes,
    });
    const effectiveMode = mode === 'auto' ? detectRexProjectionMode({ targetRoot }) : mode;
    const projection = rex.installClientProjection({
      client: clientId,
      rootDir: projectRoot,
      targetRoot,
      mode,
    });
    let clientPruned = projection.pruned;
    if (clientPruned === undefined && effectiveMode === 'entry-only') {
      clientPruned = pruneRexProjectionToEntryOnly({ targetRoot }).pruned;
    }
    if (Array.isArray(clientPruned)) {
      for (const item of clientPruned) {
        pruned.push({ client: clientId, targetRoot, name: item });
      }
    }
    return effectiveMode === 'entry-only'
      ? { ...projection, projectionMode: projection.projectionMode || 'entry-only', pruned: clientPruned || [] }
      : projection;
  });
  const conflicts = results.flatMap((result) => result.conflicts.map((skill) => ({
    client: result.client,
    skill,
    ...(result.conflictDetails?.find((detail) => detail.skillId === skill) || {}),
  })));
  const installed = results.flatMap((result) => result.installed.map((skill) => ({
    client: result.client,
    skill,
  })));
  const updated = results.flatMap((result) => (result.updated || []).map((skill) => ({
    client: result.client,
    skill,
  })));
  const adopted = results.flatMap((result) => (result.adopted || []).map((skill) => ({
    client: result.client,
    skill,
  })));
  const migrated = results.flatMap((result) => (result.migrated || []).map((skill) => ({
    client: result.client,
    skill,
  })));
  const errors = results.flatMap((result) => (result.errors || []).map((error) => ({
    client: result.client,
    ...error,
  })));
  const recoveries = results.flatMap((result) => (result.recoveries || []).map((recovery) => ({
    client: result.client,
    ...recovery,
  })));

  for (const result of results) {
    io.log(`[rex] ${result.client} workflow skills: ${result.status}`);
  }
  for (const conflict of conflicts) {
    const detail = conflict.reason ? ` (${conflict.reason})` : '';
    io.log(`[warn] Rex workflow skill retained because it is user-managed: ${conflict.client}/${conflict.skill}${detail}`);
  }

  return Object.freeze({
    kind: 'aios.rex-client-projections.v1',
    mode,
    status: conflicts.length > 0 || errors.length > 0
      ? 'conflicts'
      : installed.length + updated.length + adopted.length + migrated.length + pruned.length > 0 ? 'installed' : 'unchanged',
    clients: selectedClients,
    installed: Object.freeze(installed),
    updated: Object.freeze(updated),
    adopted: Object.freeze(adopted),
    migrated: Object.freeze(migrated),
    pruned: Object.freeze(pruned),
    conflicts: Object.freeze(conflicts),
    errors: Object.freeze(errors),
    recoveries: Object.freeze(recoveries),
    results: Object.freeze(results),
  });
}
