// Test-only oracle: actual TS store and SQLite functions, never product runtime.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import readline from 'node:readline';

let root = path.dirname(fileURLToPath(import.meta.url));
while (!fs.existsSync(path.join(root, 'mcp-server/src/contextdb/store/core.ts'))) {
  const parent = path.dirname(root);
  if (parent === root) throw new Error('repository root missing');
  root = parent;
}
const core = await import(pathToFileURL(path.join(root, 'mcp-server/src/contextdb/store/core.ts')).href);
const sqlite = await import(pathToFileURL(path.join(root, 'mcp-server/src/contextdb/store/sqlite.ts')).href);
const paths = await import(pathToFileURL(path.join(root, 'mcp-server/src/contextdb/query/paths.ts')).href);
const OriginalDate = Date;
let clock = '2026-11-27T08:00:00.000Z';
globalThis.Date = class extends OriginalDate {
  constructor(...args: any[]) { super(...(args.length ? args : [clock]) as [any]); }
  static now() { return new OriginalDate(clock).getTime(); }
} as DateConstructor;
const opened = new Set<string>();
const read = (file: string) => fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : null;
const json = (file: string) => { const raw = read(file); return raw === null ? null : JSON.parse(raw); };
const jsonl = (file: string) => (read(file) || '').split('\n').filter(s => s.trim()).flatMap(s => {
  try { return [JSON.parse(s)]; } catch { return []; }
});
const unitsTree = (value: any): any => {
  if (typeof value === 'string') return Array.from({ length: value.length }, (_, index) => value.charCodeAt(index));
  if (Array.isArray(value)) return value.map(unitsTree);
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, unitsTree(item)]));
  return value;
};
const input = readline.createInterface({ input: process.stdin });
try {
  for await (const line of input) {
    try {
      const request = JSON.parse(line);
      const { action, options = {}, now, env } = request;
      if (now) clock = now;
      if (env) {
        for (const key of ['AIOS_PROJECT_STATE_DIR', 'AIOS_HOME', 'AIOS_NO_WORKSPACE_REGISTRY']) delete process.env[key];
        Object.assign(process.env, env);
      }
      let result: any = null;
      const db = options.path;
      if (db) opened.add(db);
      switch (action) {
        case 'ensure': result = await core.ensureContextDb(options.workspaceRoot); break;
        case 'create': result = await core.createSession(options); break;
        case 'append': result = await core.appendEvent(options); break;
        case 'checkpoint': result = await core.writeCheckpoint(options); break;
        case 'latest': result = await core.findLatestSession(options.workspaceRoot, options.agent, options.project); break;
        case 'sync': result = await core.syncContextIndex(options.workspaceRoot, options); break;
        case 'rebuild': result = await core.rebuildContextIndex(options.workspaceRoot); break;
        case 'surrogateFixture': {
          const high = String.fromCharCode(0xd800), low = String.fromCharCode(0xdfff);
          const shared = { workspaceRoot: options.workspaceRoot, sessionId: 'surrogate' };
          await core.createSession({ ...shared, agent: 'a', project: 'p', goal: `goal ${high}`, tags: [`tag${low}`] });
          await core.appendEvent({ ...shared, role: 'user', text: `Text ${high} | ${low} | 😀 sep\u2028`, refs: ['z', high, low, '\ufffd', '😀'], turn: { turnId: `turn${low}`, environment: `env${high}`, workItemRefs: [low, high] } });
          await core.writeCheckpoint({ ...shared, summary: `summary${high}`, nextActions: [` next${low} `], artifacts: [`file${high}`], telemetry: { failureCategory: `MiXeD${high}END` } });
          result = true;
          break;
        }
        case 'paths': result = {
          state: paths.resolveAiosStateRoot(options.workspaceRoot, process.env),
          root: paths.resolveContextDbRoot(options.workspaceRoot, { preferLegacyExisting: true, env: process.env }),
        }; break;
        case 'snapshot': {
          const base = paths.resolveContextDbRoot(options.workspaceRoot, { preferLegacyExisting: true, env: process.env });
          const dir = path.join(base, 'sessions', options.sessionId);
          result = {
            manifest: json(path.join(base, 'manifest.json')), meta: json(path.join(dir, 'meta.json')),
            state: json(path.join(dir, 'state.json')), summary: read(path.join(dir, 'l0-summary.md')),
            continuity: json(path.join(dir, 'continuity.json')), continuitySummary: read(path.join(dir, 'continuity-summary.md')),
            events: jsonl(path.join(dir, 'l2-events.jsonl')), checkpoints: jsonl(path.join(dir, 'l1-checkpoints.jsonl')),
            sessionIndex: jsonl(path.join(base, 'index', 'sessions.jsonl')),
            eventIndex: jsonl(path.join(base, 'index', 'events.jsonl')),
            checkpointIndex: jsonl(path.join(base, 'index', 'checkpoints.jsonl')),
            sqlEvents: sqlite.timelineEventRows(path.join(base, 'index', 'context.db'), { limit: 1000 }),
            sqlCheckpoints: sqlite.timelineCheckpointRows(path.join(base, 'index', 'context.db'), { limit: 1000 }),
          };
          if (options.canonicalOnly) { delete result.sqlEvents; delete result.sqlCheckpoints; }
          if (options.units) result = unitsTree(result);
          break;
        }
        case 'index.ensure': sqlite.ensureSqliteSidecar(db); break;
        case 'index.recreate': sqlite.recreateSqliteSidecar(db); break;
        case 'index.session': sqlite.upsertSessionRow(db, options.row); break;
        case 'index.event': sqlite.upsertEventRow(db, options.row); break;
        case 'index.checkpoint': sqlite.upsertCheckpointRow(db, options.row); break;
        case 'index.latest': result = sqlite.findLatestSessionRow(db, options); break;
        case 'index.seqs': result = sqlite.getSessionIndexedSeqs(db, options.sessionId); break;
        case 'index.events': result = sqlite.searchEventRows(db, options); break;
        case 'index.checkpoints': result = sqlite.searchCheckpointRows(db, options); break;
        case 'index.byId': result = sqlite.getEventRowById(db, options.eventId); break;
        case 'index.counts': result = sqlite.countSqliteRows(db); break;
        case 'index.close': sqlite.closeSqliteSidecar(db); opened.delete(db); break;
        default: throw new Error(`unknown oracle action ${action}`);
      }
      console.log(JSON.stringify({ result }));
    } catch (error: any) { console.log(JSON.stringify({ error: error.message, code: error.code, stack: error.stack, inputLine: line })); }
  }
} finally { for (const db of opened) sqlite.closeSqliteSidecar(db); }
