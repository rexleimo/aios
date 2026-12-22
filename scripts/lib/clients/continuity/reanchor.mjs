import fs from 'node:fs';
import fsp from 'node:fs/promises';
import path from 'node:path';
import crypto from 'node:crypto';
import { resolveContextDbRoot } from '../../environment/aios/state-root.mjs';
import { readHandoffPacket, renderHandoffInjection } from '../../memory/contextdb/runtime/handoff.mjs';

export const ANCHOR_PREFIX = '<!-- AIOS CONTEXT ANCHOR v1 -->';
const MAX_ANCHOR_CHARS = 6000;

function sha256(value) {
  return crypto.createHash('sha256').update(value).digest('hex');
}

function digestId(value) {
  return sha256(value).slice(0, 16);
}

function safeDir(root, segments) {
  let current = root;
  for (const segment of segments) {
    current = path.join(current, segment);
    if (fs.existsSync(current) && fs.lstatSync(current).isSymbolicLink()) {
      throw new Error('refusing symlinked context state path');
    }
  }
  return current;
}

function clip(value, max) {
  const text = String(value || '').replace(/\s+/g, ' ').trim();
  return text.length <= max ? text : `${text.slice(0, max - 1)}…`;
}

async function latestSessionId(sessionsDir) {
  let best = null;
  try {
    for (const entry of await fsp.readdir(sessionsDir, { withFileTypes: true })) {
      if (!entry.isDirectory()) continue;
      const file = path.join(sessionsDir, entry.name, 'meta.json');
      try {
        const meta = JSON.parse(await fsp.readFile(file, 'utf8'));
        const at = Date.parse(meta.updatedAt || meta.updated_at || meta.createdAt || meta.created_at || '') || 0;
        if (!best || at > best.at) best = { id: entry.name, at };
      } catch { /* skip malformed session metadata */ }
    }
  } catch { /* no sessions */ }
  return best?.id || '';
}

function isInjectableView(packet, sessionId) {
  if (!packet || packet.claimStatus === 'superseded') return false;
  if (packet.claimStatus === 'claimed') return Boolean(sessionId) && packet.claimedBy === sessionId;
  return true;
}

async function readLatestHandoff(contextDbRoot, workspaceRoot, sessionId) {
  const sessionsDir = path.join(contextDbRoot, 'sessions');
  if (sessionId) {
    const own = await readHandoffPacket(workspaceRoot, sessionId);
    if (isInjectableView(own, sessionId)) return own;
  }
  const candidates = [];
  try {
    for (const entry of await fsp.readdir(sessionsDir, { withFileTypes: true })) {
      if (!entry.isDirectory()) continue;
      const file = path.join(sessionsDir, entry.name, 'handoff.json');
      try {
        const stat = await fsp.stat(file);
        if (stat.isFile()) candidates.push({ id: entry.name, at: stat.mtimeMs });
      } catch { /* no handoff */ }
    }
  } catch { /* no sessions */ }
  candidates.sort((a, b) => b.at - a.at);
  for (const candidate of candidates) {
    const packet = await readHandoffPacket(workspaceRoot, candidate.id);
    if (isInjectableView(packet, sessionId)) return packet;
  }
  return null;
}

async function readLatestCheckpoint(contextDbRoot, sessionId) {
  const sessionsDir = path.join(contextDbRoot, 'sessions');
  const id = sessionId && fs.existsSync(path.join(sessionsDir, sessionId))
    ? sessionId
    : await latestSessionId(sessionsDir);
  if (!id) return null;
  try {
    const raw = await fsp.readFile(path.join(sessionsDir, id, 'l1-checkpoints.jsonl'), 'utf8');
    const lines = raw.split(/\r?\n/).filter(Boolean);
    for (let i = lines.length - 1; i >= 0; i--) {
      try {
        const row = JSON.parse(lines[i]);
        if (row && (row.summary || row.status)) return row;
      } catch { /* skip malformed line */ }
    }
  } catch { /* no checkpoints */ }
  return null;
}

function readTail(file, bytes = 512 * 1024) {
  try {
    const stat = fs.statSync(file);
    const start = Math.max(0, stat.size - bytes);
    const length = stat.size - start;
    if (length <= 0) return '';
    const fd = fs.openSync(file, 'r');
    try {
      const buffer = Buffer.alloc(length);
      fs.readSync(fd, buffer, 0, length, start);
      return buffer.toString('utf8');
    } finally {
      fs.closeSync(fd);
    }
  } catch {
    return '';
  }
}

function readRecentTranscripts(contextDbRoot, sessionId) {
  const file = path.join(contextDbRoot, 'transcripts', 'projection.jsonl');
  const lines = readTail(file).split(/\r?\n/).filter(Boolean);
  const rows = [];
  for (const line of lines) {
    try {
      const row = JSON.parse(line);
      if (row && row.role && typeof row.text === 'string') rows.push(row);
    } catch { /* skip partial tail line */ }
  }
  const scoped = sessionId ? rows.filter((row) => row.sessionId === sessionId) : [];
  const picked = (sessionId ? scoped : rows).slice(-3);
  return picked;
}

async function buildAnchorContent(workspaceRoot, { sessionId = '', client = '' } = {}) {
  const contextDbRoot = resolveContextDbRoot(path.resolve(workspaceRoot), { preferLegacyExisting: true });
  const handoff = await readLatestHandoff(contextDbRoot, workspaceRoot, sessionId);
  const checkpoint = await readLatestCheckpoint(contextDbRoot, sessionId);
  const transcripts = readRecentTranscripts(contextDbRoot, sessionId);
  const sections = [
    ANCHOR_PREFIX,
    '## AIOS Context Anchor',
    `- Workspace: ${path.resolve(workspaceRoot)}`,
    `- Session: ${sessionId || '(none)'}${client ? ` (${client})` : ''}`,
  ];
  const handoffText = handoff ? renderHandoffInjection(handoff).trim() : '';
  sections.push('', '### Handoff', handoffText || '(none)');
  const checkpointText = checkpoint
    ? [`- Status: ${checkpoint.status || 'unknown'}`, checkpoint.summary ? `- Summary: ${clip(checkpoint.summary, 600)}` : '',
      Array.isArray(checkpoint.nextActions) && checkpoint.nextActions.length
        ? `- Next: ${clip(checkpoint.nextActions.join('; '), 400)}` : ''].filter(Boolean).join('\n')
    : '';
  sections.push('', '### Latest Checkpoint', checkpointText || '(none)');
  const transcriptText = transcripts.length
    ? transcripts.map((row) => `- [${row.client || 'client'}/${row.sessionId || 'session'}] ${row.role}: ${clip(row.text, 220)}`).join('\n')
    : '';
  sections.push('', '### Recent Transcripts', transcriptText || '(none)');
  let content = sections.join('\n').trimEnd();
  if (content.length > MAX_ANCHOR_CHARS) content = `${content.slice(0, MAX_ANCHOR_CHARS - 1)}…`;
  const anchorId = digestId(content);
  content = `${content}\n- Anchor: ${anchorId}\n`;
  return { content, anchorId };
}

async function writeAtomic(file, text) {
  await fsp.mkdir(path.dirname(file), { recursive: true });
  const tmp = `${file}.tmp.${process.pid}.${crypto.randomUUID().slice(0, 8)}`;
  await fsp.writeFile(tmp, text, { encoding: 'utf8', mode: 0o600 });
  try {
    await fsp.rename(tmp, file);
  } catch (error) {
    await fsp.unlink(tmp).catch(() => {});
    throw error;
  }
}

export async function prepareAnchor(workspaceRoot, {
  sessionId = '', client = '', reason = 'reload', now = new Date().toISOString(),
} = {}) {
  const root = path.resolve(workspaceRoot);
  const reloadDir = safeDir(root, ['.aios', 'context-db', 'reload']);
  await fsp.mkdir(reloadDir, { recursive: true, mode: 0o700 });
  if (fs.lstatSync(reloadDir).isSymbolicLink()) throw new Error('refusing symlinked context reload directory');
  const key = digestId(`${client}|${sessionId || 'default'}`);
  const statePath = path.join(reloadDir, `anchor-${key}.json`);
  const { content, anchorId } = await buildAnchorContent(root, { sessionId, client });
  let prior = null;
  try { prior = JSON.parse(await fsp.readFile(statePath, 'utf8')); } catch { /* first run */ }
  const same = Boolean(prior && prior.anchorId === anchorId && prior.sessionId === (sessionId || ''));
  const hookDelivery = reason === 'hook-compact';
  if (same && prior.delivered) {
    if (hookDelivery) {
      return {
        ok: true, anchorId, prefix: ANCHOR_PREFIX, block: content, path: statePath,
        changed: false, injected: true, duplicate: true, state: prior,
      };
    }
    return {
      ok: true, anchorId, prefix: ANCHOR_PREFIX, block: '', path: statePath,
      changed: false, injected: false, duplicate: true, state: prior,
    };
  }
  const deliveries = Number(prior?.deliveries) || 0;
  const state = {
    schemaVersion: 1,
    prefix: ANCHOR_PREFIX,
    anchorId,
    contentHash: sha256(content),
    sessionId: sessionId || '',
    client: client || '',
    delivered: true,
    deliveries: deliveries + 1,
    lastReason: reason,
    updatedAt: now,
  };
  await writeAtomic(statePath, `${JSON.stringify(state, null, 2)}\n`);
  return {
    ok: true, anchorId, prefix: ANCHOR_PREFIX, block: content, path: statePath,
    changed: true, injected: true, duplicate: false, state,
  };
}

function parseReloadArgs(args) {
  const options = { sessionId: '', client: '', workspace: '', text: false };
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === '--session' || arg === '--client' || arg === '--workspace') {
      const value = args[i + 1];
      if (typeof value !== 'string') throw new Error(`Missing value for ${arg}`);
      i++;
      if (arg === '--session') options.sessionId = value;
      else if (arg === '--client') options.client = value;
      else options.workspace = value;
    } else if (arg === '--text') {
      options.text = true;
    } else if (arg === 'reload') {
      continue;
    } else if (arg === '--help' || arg === '-h') {
      options.help = true;
    } else {
      throw new Error(`Unknown context option: ${arg}`);
    }
  }
  return options;
}

export async function runContextCommand(args = [], {
  rootDir = process.cwd(), projectRoot = process.cwd(), stdout = process.stdout, stderr = process.stderr,
} = {}) {
  try {
    if (!Array.isArray(args) || args[0] !== 'reload') {
      stderr.write('Usage: aios context reload [--session <id>] [--client <id>] [--workspace <path>] [--text]\n');
      return { exitCode: 2 };
    }
    const options = parseReloadArgs(args);
    if (options.help) {
      stdout.write('Usage: aios context reload [--session <id>] [--client <id>] [--workspace <path>] [--text]\n');
      return { exitCode: 0 };
    }
    const root = options.workspace ? path.resolve(projectRoot || rootDir, options.workspace) : path.resolve(projectRoot || rootDir);
    const result = await prepareAnchor(root, {
      sessionId: options.sessionId,
      client: options.client,
      reason: 'cli-reload',
    });
    if (options.text) {
      if (result.block) stdout.write(result.block.endsWith('\n') ? result.block : `${result.block}\n`);
      return { exitCode: 0 };
    }
    stdout.write(`${JSON.stringify(result, null, 2)}\n`);
    return { exitCode: 0 };
  } catch (error) {
    stderr.write(`[aios-context] ${error instanceof Error ? error.message : String(error)}\n`);
    return { exitCode: 1 };
  }
}
