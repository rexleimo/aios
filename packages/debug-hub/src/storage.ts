import { randomUUID } from 'node:crypto';
import { existsSync } from 'node:fs';
import { appendFile, mkdir, readdir, readFile, rm, unlink, writeFile } from 'node:fs/promises';
import { extname, isAbsolute, join, resolve } from 'node:path';
import type {
  CleanupReport, CompactContext, DebugEvent, DebugSession, HealthReport,
  InstrumentFile, InstrumentRecord, LogEntry, LogLevel, SearchQuery,
  SessionDetail, SpanSummary, Stats, TimelineItem, Trace,
} from './types.js';

const SUBDIRS = ['logs', 'traces', 'sessions', 'events', 'instruments'] as const;
const DISCOVERY_EXTS = new Set(['.ts', '.tsx', '.js', '.jsx', '.py', '.go', '.rs']);
const SKIPPED_DIRS = new Set(['.git', 'node_modules']);
const LEVEL_SEVERITY: Record<LogLevel, number> = { debug: 0, info: 1, warn: 2, error: 3, fatal: 4 };

function sanitizeId(id: string): string {
  if (typeof id !== 'string' || !id || id.includes('..') || id.includes('/') || id.includes('\\')) {
    throw new Error(`Invalid id: "${id}" contains path traversal characters`);
  }
  return id;
}

function todayFile(baseDir: string, subdir: string): string {
  const now = new Date();
  const stamp = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
  return join(baseDir, subdir, `${stamp}.jsonl`);
}

async function discoverFiles(workspace: string, marker: string): Promise<string[]> {
  const root = isAbsolute(workspace) ? workspace : resolve(process.cwd(), workspace);
  if (!existsSync(root)) return [];
  const matches: string[] = [];
  const stack = [root];
  while (stack.length > 0) {
    const dir = stack.pop()!;
    const entries = await readdir(dir, { withFileTypes: true }).catch(() => []);
    for (const entry of entries) {
      const fullPath = join(dir, entry.name);
      if (entry.isDirectory()) {
        if (!SKIPPED_DIRS.has(entry.name)) stack.push(fullPath);
        continue;
      }
      if (!entry.isFile() || !DISCOVERY_EXTS.has(extname(entry.name).toLowerCase())) continue;
      const buf = await readFile(fullPath).catch(() => null);
      if (buf && !buf.subarray(0, 8192).includes(0) && buf.toString('utf-8').includes(marker)) {
        matches.push(fullPath);
      }
    }
  }
  return matches;
}

function materializeTrace(logs: LogEntry[], traceId: string): Trace | null {
  const matched = logs.filter((l) => l.trace?.traceId === traceId).sort((a, b) => a.timestamp - b.timestamp);
  if (matched.length === 0) return null;

  const spans = new Map<string, SpanSummary>();
  const first = new Map<string, number>();
  const last = new Map<string, number>();
  const parents = new Map<string, string | undefined>();
  const order: string[] = [];

  for (const row of matched) {
    const sid = row.trace?.spanId;
    if (!sid) continue;
    const existing = spans.get(sid);
    if (!existing) {
      spans.set(sid, { spanId: sid, message: row.message, level: row.level });
      order.push(sid);
      first.set(sid, row.timestamp);
      parents.set(sid, row.trace?.parentSpanId);
    } else if (LEVEL_SEVERITY[row.level] > LEVEL_SEVERITY[existing.level]) {
      existing.level = row.level;
    }
    last.set(sid, row.timestamp);
  }

  const children = new Map<string, string[]>();
  for (const key of order) {
    const span = spans.get(key)!;
    const start = first.get(key)!;
    const end = last.get(key)!;
    if (start < end) span.duration = end - start;
    const parent = parents.get(key);
    if (parent && spans.has(parent)) {
      const list = children.get(parent) ?? [];
      list.push(key);
      children.set(parent, list);
    }
  }

  const buildTree = (key: string, seen: Set<string>): SpanSummary => {
    if (seen.has(key)) throw new Error('Circular span parent reference in trace');
    const nextSeen = new Set(seen).add(key);
    const span: SpanSummary = { ...spans.get(key)! };
    const kids = children.get(key);
    if (kids?.length) span.children = kids.map((k) => buildTree(k, nextSeen));
    return span;
  };

  const rootLog = matched.find((r) => !r.trace?.parentSpanId) ?? matched[0];
  const rootSpanId = rootLog.trace?.spanId;
  const rootSpan: SpanSummary = rootSpanId && spans.has(rootSpanId)
    ? buildTree(rootSpanId, new Set())
    : { spanId: rootSpanId ?? 'unknown', message: rootLog.message, level: rootLog.level };

  const tags: Record<string, string> = {};
  let errorCount = 0;
  for (const row of matched) {
    if (row.tags) Object.assign(tags, row.tags);
    if (row.level === 'error' || row.level === 'fatal') errorCount++;
  }
  const startTime = matched[0].timestamp;
  const endTime = matched[matched.length - 1].timestamp;
  return {
    traceId, startTime, endTime, duration: endTime - startTime,
    spanCount: spans.size, errorCount, rootSpan,
    ...(Object.keys(tags).length > 0 ? { tags } : {}),
  };
}

export class Storage {
  private readonly baseDir: string;
  private readonly pendingTraces = new Map<string, NodeJS.Timeout>();
  private invalidEvents = 0;

  constructor(baseDir: string) {
    this.baseDir = baseDir;
  }

  private async ensureDirs(): Promise<void> {
    await Promise.all(SUBDIRS.map((sub) => mkdir(join(this.baseDir, sub), { recursive: true })));
  }

  private async listFilesDesc(subdir: string, ext: string): Promise<string[]> {
    const dir = join(this.baseDir, subdir);
    if (!existsSync(dir)) return [];
    return (await readdir(dir)).filter((n) => n.endsWith(ext)).sort().reverse();
  }

  private async readJsonl<T>(subdir: string, limit: number, countInvalid: boolean): Promise<T[]> {
    const rows: T[] = [];
    for (const file of await this.listFilesDesc(subdir, '.jsonl')) {
      const content = await readFile(join(this.baseDir, subdir, file), 'utf-8');
      for (const line of content.split('\n')) {
        if (!line.trim()) continue;
        try {
          rows.push(JSON.parse(line) as T);
        } catch {
          if (countInvalid) this.invalidEvents++;
          continue;
        }
        if (!countInvalid && rows.length >= limit) break;
      }
      if (rows.length >= limit) break;
    }
    return rows.slice(0, limit);
  }

  private async writeJsonFile(subdir: string, id: string, data: unknown): Promise<void> {
    await writeFile(join(this.baseDir, subdir, `${sanitizeId(id)}.json`), JSON.stringify(data, null, 2), 'utf-8');
  }

  private async readJsonFile<T>(subdir: string, id: string): Promise<T | null> {
    const file = join(this.baseDir, subdir, `${sanitizeId(id)}.json`);
    if (!existsSync(file)) return null;
    try { return JSON.parse(await readFile(file, 'utf-8')) as T; } catch { return null; }
  }

  private async listJsonFiles<T>(subdir: string, limit?: number): Promise<T[]> {
    const files = (await this.listFilesDesc(subdir, '.json')).slice(0, limit);
    const items: T[] = [];
    for (const file of files) {
      try { items.push(JSON.parse(await readFile(join(this.baseDir, subdir, file), 'utf-8')) as T); } catch {}
    }
    return items;
  }

  async writeLog(entry: LogEntry): Promise<void> {
    await this.ensureDirs();
    await appendFile(todayFile(this.baseDir, 'logs'), `${JSON.stringify(entry)}\n`, 'utf-8');
    const traceId = entry.trace?.traceId;
    if (!traceId) return;
    const existing = this.pendingTraces.get(traceId);
    if (existing) clearTimeout(existing);
    const timer = setTimeout(() => { this.pendingTraces.delete(traceId); void this.materializeOne(traceId); }, 200);
    timer.unref?.();
    this.pendingTraces.set(traceId, timer);
  }

  private async materializeOne(traceId: string): Promise<void> {
    try {
      const trace = materializeTrace(await this.readLogs(10000), traceId);
      if (trace) await this.writeTrace(trace);
    } catch { /* best-effort */ }
  }

  async flushPendingTraces(): Promise<void> {
    const ids = [...this.pendingTraces.keys()];
    this.cancelPendingTraces();
    for (const id of ids) await this.materializeOne(id);
  }

  cancelPendingTraces(): void {
    for (const timer of this.pendingTraces.values()) clearTimeout(timer);
    this.pendingTraces.clear();
  }

  async readLogs(limit = 1000): Promise<LogEntry[]> { return this.readJsonl<LogEntry>('logs', limit, false); }

  async searchLogs(query: SearchQuery): Promise<LogEntry[]> {
    const limit = query.limit ?? 100;
    const logs = await this.readLogs(limit * (query.since ? 10 : 5));
    const needle = query.keyword?.toLowerCase();
    return logs.filter((entry) => (
      (!needle || entry.message.toLowerCase().includes(needle)) &&
      (!query.level || entry.level === query.level) &&
      (!query.since || entry.timestamp >= query.since) &&
      (!query.module || entry.source?.module === query.module) &&
      (!query.traceId || entry.trace?.traceId === query.traceId)
    )).slice(0, limit);
  }

  async writeTrace(trace: Trace): Promise<void> {
    await this.ensureDirs();
    await this.writeJsonFile('traces', trace.traceId, trace);
  }

  async getTrace(traceId: string): Promise<Trace | null> { return this.readJsonFile<Trace>('traces', traceId); }
  async listTraces(limit = 50): Promise<Trace[]> { return this.listJsonFiles<Trace>('traces', limit); }

  async getStats(): Promise<Stats> {
    const [logs, traces] = await Promise.all([this.readLogs(), this.listTraces()]);
    const levelCounts: Record<LogLevel, number> = { debug: 0, info: 0, warn: 0, error: 0, fatal: 0 };
    const recentErrors: Stats['recentErrors'] = [];
    for (const row of logs) {
      if (row.level in levelCounts) levelCounts[row.level]++;
      if (row.level === 'error' || row.level === 'fatal') {
        recentErrors.push({ message: row.message, timestamp: row.timestamp, traceId: row.trace?.traceId });
      }
    }
    return {
      totalLogs: logs.length, totalTraces: traces.length,
      errorCount: levelCounts.error + levelCounts.fatal, levelCounts,
      recentErrors: recentErrors.slice(0, 20),
    };
  }

  async clearLogs(olderThan?: number): Promise<void> {
    const logsDir = join(this.baseDir, 'logs');
    if (!existsSync(logsDir)) return;
    if (!olderThan) {
      this.cancelPendingTraces();
      await Promise.all([rm(logsDir, { recursive: true, force: true }), rm(join(this.baseDir, 'traces'), { recursive: true, force: true })]);
      return;
    }
    for (const file of await this.listFilesDesc('logs', '.jsonl')) {
      const fullPath = join(logsDir, file);
      const kept = (await readFile(fullPath, 'utf-8')).split('\n').filter((line) => {
        if (!line.trim()) return false;
        try { return (JSON.parse(line) as LogEntry).timestamp >= olderThan; } catch { return false; }
      });
      if (kept.length === 0) await unlink(fullPath);
      else await writeFile(fullPath, `${kept.join('\n')}\n`, 'utf-8');
    }
  }

  async createSession(input: { sessionId?: string; objective: string; workspace?: string; agent?: string; tags?: Record<string, string> }): Promise<DebugSession> {
    await this.ensureDirs();
    const sessionId = sanitizeId(input.sessionId ?? randomUUID());
    const now = Date.now();
    const session: DebugSession = {
      sessionId, objective: input.objective, workspace: input.workspace,
      agent: input.agent, tags: input.tags, status: 'active', startedAt: now, updatedAt: now,
    };
    await this.writeJsonFile('sessions', sessionId, session);
    return session;
  }

  async getSession(sessionId: string): Promise<DebugSession | null> { return this.readJsonFile<DebugSession>('sessions', sessionId); }
  async listSessions(): Promise<DebugSession[]> { return this.listJsonFiles<DebugSession>('sessions'); }

  async recordEvent(input: Partial<DebugEvent> & { message: string }): Promise<DebugEvent> {
    await this.ensureDirs();
    const event: DebugEvent = {
      eventId: input.eventId ?? randomUUID(), timestamp: input.timestamp ?? Date.now(),
      kind: input.kind ?? 'note', level: input.level ?? 'info', message: input.message,
      sessionId: input.sessionId, runId: input.runId, hypothesisId: input.hypothesisId,
      trace: input.trace, source: input.source, payload: input.payload, tags: input.tags,
    };
    await appendFile(todayFile(this.baseDir, 'events'), `${JSON.stringify(event)}\n`, 'utf-8');
    if (event.sessionId) {
      const session = await this.getSession(event.sessionId);
      if (session) {
        session.updatedAt = Math.max(session.updatedAt, event.timestamp);
        await this.writeJsonFile('sessions', event.sessionId, session);
      }
    }
    return event;
  }

  async readEvents(limit = 1000): Promise<DebugEvent[]> { return this.readJsonl<DebugEvent>('events', limit, true); }

  async getSessionDetail(sessionId: string): Promise<SessionDetail | null> {
    const session = await this.getSession(sessionId);
    if (!session) return null;
    const events = (await this.readEvents()).filter((e) => e.sessionId === sessionId);
    const traceIds = [...new Set(events.map((e) => e.trace?.traceId).filter((id): id is string => Boolean(id)))];
    const traces = (await Promise.all(traceIds.map((id) => this.getTrace(id)))).filter((t): t is Trace => t !== null);
    return { session, events, traces };
  }

  async getTimeline(query: { sessionId?: string; limit?: number } = {}): Promise<TimelineItem[]> {
    const limit = query.limit ?? 100;
    const [events, logs] = await Promise.all([this.readEvents(limit * 2), this.readLogs(limit * 2)]);
    const items: TimelineItem[] = [];
    for (const ev of events) {
      if (query.sessionId && ev.sessionId !== query.sessionId) continue;
      items.push({
        timestamp: ev.timestamp, kind: ev.kind, level: ev.level, message: ev.message,
        sessionId: ev.sessionId, runId: ev.runId, traceId: ev.trace?.traceId,
        spanId: ev.trace?.spanId, hypothesisId: ev.hypothesisId, payload: ev.payload,
      });
    }
    for (const row of logs) {
      const sid = row.tags?.sessionId;
      if (query.sessionId && sid !== query.sessionId) continue;
      items.push({
        timestamp: row.timestamp, kind: 'log', level: row.level, message: row.message,
        sessionId: sid, traceId: row.trace?.traceId, spanId: row.trace?.spanId, payload: row.data,
      });
    }
    return items.sort((a, b) => a.timestamp - b.timestamp).slice(-limit);
  }

  async getHealth(): Promise<HealthReport> {
    const [logs, traces, sessions, events] = await Promise.all([
      this.readLogs(), this.listTraces(), this.listSessions(), this.readEvents(),
    ]);
    const latest = logs.reduce<number | undefined>((acc, r) => (acc === undefined ? r.timestamp : Math.max(acc, r.timestamp)), undefined);
    return {
      status: 'ok', schemaVersion: '0.3.0', dataDir: this.baseDir,
      totalLogs: logs.length, totalTraces: traces.length,
      totalSessions: sessions.length, totalEvents: events.length,
      invalidEvents: this.invalidEvents,
      ...(latest !== undefined ? { latestLogTimestamp: latest } : {}),
    };
  }

  async getCompactContext(query: { sessionId?: string; limit?: number } = {}): Promise<CompactContext> {
    const stats = await this.getStats();
    const session = query.sessionId ? (await this.getSession(query.sessionId)) ?? undefined : undefined;
    const timeline = !query.sessionId || session ? await this.getTimeline({ sessionId: query.sessionId, limit: query.limit ?? 20 }) : [];
    return { ...(session ? { session } : {}), stats, timeline, recentErrors: stats.recentErrors };
  }

  async recordInstrument(sessionId: string, files: Array<{ path: string; lineCount?: number }>): Promise<InstrumentRecord> {
    await this.ensureDirs();
    const cleanId = sanitizeId(sessionId);
    const existing = await this.readJsonFile<InstrumentRecord>('instruments', cleanId);
    const seen = new Set<string>();
    const merged: InstrumentFile[] = [];
    for (const item of [...(existing?.files ?? []), ...files.map((f) => ({ path: f.path, lineCount: f.lineCount ?? 0 }))]) {
      if (!seen.has(item.path)) { seen.add(item.path); merged.push(item); }
    }
    const record: InstrumentRecord = { sessionId: cleanId, marker: `DH:${cleanId}`, instrumentedAt: Date.now(), files: merged };
    await this.writeJsonFile('instruments', cleanId, record);
    return record;
  }

  async listInstruments(sessionId?: string): Promise<InstrumentRecord[]> {
    const records = await this.listJsonFiles<InstrumentRecord>('instruments');
    return sessionId ? records.filter((r) => r.sessionId === sessionId) : records;
  }

  async cleanupInstruments(sessionId: string, workspace?: string, dryRun = false): Promise<CleanupReport> {
    const cleanId = sanitizeId(sessionId);
    const marker = `DH:${cleanId}`;
    const record = await this.readJsonFile<InstrumentRecord>('instruments', cleanId);
    const paths = record?.files.length
      ? record.files.map((f) => f.path).filter((p) => typeof p === 'string' && existsSync(p))
      : workspace ? await discoverFiles(workspace, marker) : [];

    let filesScanned = 0, filesModified = 0, linesRemoved = 0;
    for (const filePath of paths) {
      filesScanned++;
      try {
        const lines = (await readFile(filePath, 'utf-8')).split('\n');
        const kept = lines.filter((line) => !line.includes(marker));
        const removed = lines.length - kept.length;
        if (removed > 0) {
          linesRemoved += removed;
          filesModified++;
          if (!dryRun) await writeFile(filePath, kept.join('\n'), 'utf-8');
        }
      } catch { /* ignore disappeared/unreadable files */ }
    }
    return { sessionId: cleanId, filesScanned, filesModified, linesRemoved, dryRun };
  }
}
